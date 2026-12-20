package flatten

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"unicode/utf8"
)

// Input limits of one page.
const (
	// DefaultMaxPageBytes is the size cap of one reply page when Options.MaxPageBytes is 0. The largest row of the
	// replies captured from real brokers is one client of show client * stats detail, 17,865 bytes as the broker
	// indents it; a page of today's default sempPageSize of 100 such rows is 1.8 MB. 8 MiB leaves four times that
	// for longer names and newer firmware. A larger page size needs a larger cap: about 80 KiB per row.
	DefaultMaxPageBytes = 8 << 20
	// maxCookieBytes caps the more-cookie content exactly as showcmd's Pager.Next does.
	maxCookieBytes = 64 << 10
	// cookieRecordBytes caps the bytes recorded while a more-cookie is open: its content, its end tag and room for
	// whitespace in that tag. The content is checked against maxCookieBytes once the end tag is read.
	cookieRecordBytes = maxCookieBytes + 1<<10
	// maxTextBytes caps the text kept of one leaf. The longest text leaf in the replies captured from real brokers
	// is 47 bytes (a queue's network-topic), the longest in the hand-written scenarios a 606-byte certificate; SEMP
	// names and topics are at most 250 bytes. A longer metric text is a bad value; a longer label value drops the
	// samples of its row.
	maxTextBytes    = 4 << 10
	readBufferBytes = 32 << 10
	maxUTF8Bytes    = utf8.UTFMax
)

// replacementChar is U+FFFD, written in place of every byte sequence that is not a valid XML character.
const replacementChar = string(utf8.RuneError)

// errPageTooLarge and errCookieTooLarge end a page; the parser turns them into a parse *Error.
var (
	errPageTooLarge   = errors.New("page too large")
	errCookieTooLarge = errors.New("more-cookie too large")
)

// readFailure carries an error of the body reader through encoding/xml, which returns it as it is, so the parser can
// tell it from an error of the reply's content.
type readFailure struct {
	err error
}

func (e *readFailure) Error() string {
	return e.err.Error()
}

func (e *readFailure) Unwrap() error {
	return e.err
}

// readErr wraps an error of the body reader, except io.EOF, which encoding/xml must see as it is.
func readErr(err error) error {
	if err == io.EOF { // bufio returns io.EOF itself, and encoding/xml compares it with ==
		return err
	}
	return &readFailure{err: err}
}

// pageReader feeds encoding/xml one byte at a time (it implements io.ByteReader, so the decoder adds no buffer of
// its own and its input offset is exact). It
//   - fails the page once it handed out more than max bytes, counted after the replacement below, so a page of
//     invalid bytes (one byte each, three as U+FFFD) cannot hand the decoder three times the cap,
//   - replaces every invalid UTF-8 sequence and every character XML 1.0 forbids with U+FFFD, so a stray byte in one
//     text value cannot fail the whole page and every label value is valid UTF-8,
//   - records its output while a more-cookie is open, up to cookieRecordBytes.
type pageReader struct {
	r        *bufio.Reader
	read     int64 // bytes handed out
	max      int64
	out      []byte // bytes of a decoded character not yet handed out
	replaced int    // characters replaced with U+FFFD
	rec      *bytes.Buffer
}

func newPageReader(r io.Reader, max int64) *pageReader {
	return &pageReader{r: bufio.NewReaderSize(r, readBufferBytes), max: max}
}

// ReadByte returns the next byte of the sanitized input. Printable ASCII and whitespace take the fast path; any
// other byte goes through fill.
func (p *pageReader) ReadByte() (byte, error) {
	var b byte
	if len(p.out) > 0 {
		b, p.out = p.out[0], p.out[1:]
	} else {
		c, err := p.r.ReadByte()
		if err != nil {
			return 0, readErr(err)
		}
		if (c >= ' ' && c < utf8.RuneSelf) || c == '\n' || c == '\t' || c == '\r' {
			if p.read++; p.read > p.max {
				return 0, errPageTooLarge
			}
			b = c
		} else {
			_ = p.r.UnreadByte() // cannot fail right after ReadByte
			if err := p.fill(); err != nil {
				return 0, err
			}
			b, p.out = p.out[0], p.out[1:]
		}
	}
	if p.rec != nil {
		if p.rec.Len() >= cookieRecordBytes {
			return 0, errCookieTooLarge
		}
		p.rec.WriteByte(b)
	}
	return b, nil
}

// Read implements io.Reader, which xml.NewDecoder takes; the decoder itself reads through ReadByte only.
func (p *pageReader) Read(b []byte) (int, error) {
	for i := range b {
		c, err := p.ReadByte()
		if err != nil {
			return i, err
		}
		b[i] = c
	}
	return len(b), nil
}

// fill decodes the next character of the input into out, or U+FFFD when it is not a valid XML character. ReadByte
// calls it right after unreading a byte, so the peek holds at least that byte.
func (p *pageReader) fill() error {
	peek, err := p.r.Peek(maxUTF8Bytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return readErr(err)
	}
	r, size := rune(peek[0]), 1
	if peek[0] >= utf8.RuneSelf {
		r, size = utf8.DecodeRune(peek)
	}
	p.out = append(p.out[:0], peek[:size]...)
	_, _ = p.r.Discard(size) // cannot fail: the bytes were just peeked
	if !xmlChar(r, size) {
		p.replaced++
		p.out = append(p.out[:0], replacementChar...)
	}
	if p.read += int64(len(p.out)); p.read > p.max {
		return errPageTooLarge
	}
	return nil
}

// xmlChar reports whether the decoded rune r of size bytes is a character XML 1.0 allows: not an invalid UTF-8
// sequence (RuneError of size 1, which also covers surrogates), not a control character other than tab, newline and
// carriage return, and not U+FFFE or U+FFFF.
func xmlChar(r rune, size int) bool {
	switch {
	case r == utf8.RuneError && size == 1:
		return false
	case r < ' ':
		return r == '\t' || r == '\n' || r == '\r'
	case r == 0xFFFE || r == 0xFFFF:
		return false
	}
	return true
}

// startRecording starts recording the bytes handed out from now on.
func (p *pageReader) startRecording() {
	p.rec = &bytes.Buffer{}
}

// stopRecording returns the recorded bytes up to the last end tag (the one that ended the recording) and stops.
func (p *pageReader) stopRecording() string {
	b := p.rec.Bytes()
	p.rec = nil
	if i := bytes.LastIndex(b, []byte("</")); i >= 0 {
		return string(b[:i])
	}
	return ""
}
