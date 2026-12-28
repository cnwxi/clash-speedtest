package main

import (
	"bufio"
	"io"
	"strings"
)

func scanTSV(reader io.Reader, onHeader func([]string), onRow func([]string)) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 4*1024*1024)
	headerRead := false
	headerWidth := 0
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			continue
		}
		cells := strings.Split(line, "\t")
		if !headerRead {
			headerRead = true
			headerWidth = len(cells)
			onHeader(cells)
			continue
		}
		// The CLI prints a final "save config file to" notice after its TSV
		// stream when -output is set. Ignore that non-row line.
		if len(cells) != headerWidth {
			continue
		}
		onRow(cells)
	}
	return scanner.Err()
}
