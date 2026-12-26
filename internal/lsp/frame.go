package lsp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// MaxMessage is the largest message the server reads. A larger one is read
// past and thrown away: see Serve for what follows from that.
const MaxMessage = 64 << 20

// maxHeader is the most the header lines of one message may take together.
const maxHeader = 8 << 10

// errHeader means the stream is no longer in step: there is no way to find
// the start of the next message, so the server ends.
var errHeader = errors.New("lsp: the message header cannot be read")

// tooLarge is returned for a message that was skipped for its size.
type tooLarge struct{ size int64 }

func (e *tooLarge) Error() string {
	return fmt.Sprintf("lsp: a message of %d bytes is over the limit of %d", e.size, MaxMessage)
}

// reader takes messages off the stream: header lines, an empty line, then as
// many bytes as Content-Length says.
type reader struct{ r *bufio.Reader }

func newReader(in io.Reader) *reader {
	return &reader{r: bufio.NewReaderSize(in, 64<<10)}
}

// next returns the body of the next message. It returns io.EOF when the
// stream ends between two messages, *tooLarge for a message that was skipped
// (the stream is in step and next can be called again), and errHeader or a
// read error when the stream is of no more use.
func (r *reader) next() ([]byte, error) {
	length := int64(-1)
	seen := 0
	for first := true; ; first = false {
		line, err := r.r.ReadSlice('\n')
		if err != nil {
			if err == io.EOF && first && len(line) == 0 {
				return nil, io.EOF
			}
			if err == bufio.ErrBufferFull {
				return nil, fmt.Errorf("%w: a header line is too long", errHeader)
			}
			if err == io.EOF {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if seen += len(line); seen > maxHeader {
			return nil, fmt.Errorf("%w: more than %d bytes of header", errHeader, maxHeader)
		}
		text := strings.TrimRight(string(line), "\r\n")
		if text == "" {
			break
		}
		name, value, ok := strings.Cut(text, ":")
		if !ok {
			return nil, fmt.Errorf("%w: a header line without a colon", errHeader)
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil || n < 0 || length >= 0 {
				return nil, fmt.Errorf("%w: Content-Length is not one number", errHeader)
			}
			length = n
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("%w: no Content-Length", errHeader)
	}
	if length > MaxMessage {
		if _, err := io.CopyN(io.Discard, r.r, length); err != nil {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, &tooLarge{size: length}
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r.r, body); err != nil {
		return nil, io.ErrUnexpectedEOF
	}
	return body, nil
}

// frame puts the header in front of a message.
func frame(body []byte) []byte {
	head := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n"
	out := make([]byte, 0, len(head)+len(body))
	return append(append(out, head...), body...)
}
