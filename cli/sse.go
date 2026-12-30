package main

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

type sseEvent struct {
	Event string
	Data  string
}

type sseParser struct {
	reader     *bufio.Reader
	maxLine    int
	maxData    int
	eventName  string
	dataLines  []string
	dataLength int
}

func newSSEParser(reader io.Reader, maxLine, maxData int) *sseParser {
	return &sseParser{reader: bufio.NewReaderSize(reader, 64*1024), maxLine: maxLine, maxData: maxData}
}

func (p *sseParser) Next() (sseEvent, error) {
	for {
		line, complete, err := p.readLine()
		if err != nil && !complete && line == "" {
			return sseEvent{}, err
		}
		if len(line) > p.maxLine {
			return sseEvent{}, errors.New("frame_too_large")
		}
		if line == "" {
			if complete && len(p.dataLines) > 0 || p.eventName != "" {
				event := sseEvent{Event: p.eventName, Data: strings.Join(p.dataLines, "\n")}
				p.eventName = ""
				p.dataLines = nil
				p.dataLength = 0
				if event.Data != "" || event.Event != "" {
					return event, nil
				}
			}
			if !complete && err == io.EOF {
				return sseEvent{}, io.EOF
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field := line
		value := ""
		if colon := strings.IndexByte(line, ':'); colon >= 0 {
			field = line[:colon]
			value = line[colon+1:]
			if strings.HasPrefix(value, " ") {
				value = value[1:]
			}
		}
		switch field {
		case "event":
			p.eventName = value
		case "data":
			p.dataLength += len(value) + 1
			if p.dataLength > p.maxData {
				return sseEvent{}, errors.New("frame_too_large")
			}
			p.dataLines = append(p.dataLines, value)
		}
		if err == io.EOF {
			if p.eventName != "" || len(p.dataLines) > 0 {
				event := sseEvent{Event: p.eventName, Data: strings.Join(p.dataLines, "\n")}
				p.eventName = ""
				p.dataLines = nil
				p.dataLength = 0
				if event.Data != "" || event.Event != "" {
					return event, nil
				}
			}
			return sseEvent{}, io.EOF
		}
	}
}

func (p *sseParser) readLine() (string, bool, error) {
	var builder strings.Builder
	for {
		b, err := p.reader.ReadByte()
		if err != nil {
			if builder.Len() > 0 {
				return builder.String(), false, err
			}
			return "", false, err
		}
		if b == '\n' {
			return builder.String(), true, nil
		}
		if b == '\r' {
			next, nextErr := p.reader.Peek(1)
			if nextErr == nil && len(next) == 1 && next[0] == '\n' {
				_, _ = p.reader.ReadByte()
			}
			return builder.String(), true, nil
		}
		builder.WriteByte(b)
		if builder.Len() > p.maxLine {
			return builder.String(), false, errors.New("frame_too_large")
		}
	}
}
