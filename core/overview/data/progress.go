package data

import (
	"io"
	"net/http"
)

// counted tells how much of a download has arrived. It leaves out what is too small to wait
// for, and what does not say how large it is.
type counted struct {
	io.ReadCloser
	done, total int64
	reached     func(done, total int64)
}

func (c *counted) Read(into []byte) (int, error) {
	n, err := c.ReadCloser.Read(into)
	c.done += int64(n)
	if c.total >= 1<<20 {
		c.reached(c.done, c.total)
	}
	return n, err
}

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(request *http.Request) (*http.Response, error) { return t(request) }

// Counted returns next, with the bar of the box that is open moved by what is downloaded
// through it. It has to be read by the program's part that opened the box.
func (p *Progress) Counted(next http.RoundTripper) http.RoundTripper {
	return transport(func(request *http.Request) (*http.Response, error) {
		response, err := next.RoundTrip(request)
		if err == nil && response.StatusCode == http.StatusOK {
			response.Body = &counted{ReadCloser: response.Body, total: response.ContentLength, reached: p.reached}
		}
		return response, err
	})
}
