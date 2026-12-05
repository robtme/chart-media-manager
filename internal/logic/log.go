package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// defaultLogLimit is how many entries FindLogs returns when the filter sets no limit.
	defaultLogLimit = 100
	// maxTailLines caps how many lines FindLogs reads from the end of the file, so a filter few lines match
	// can't read a whole log.
	maxTailLines = 100_000
	// oversampleRate is how many lines FindLogs reads per entry asked for, in case many are filtered out.
	oversampleRate = 10
)

// ClearLogs empties the log file. The logger appends, so it carries on writing from the start.
func (s *Service) ClearLogs() error {
	if err := os.Truncate(s.logPath, 0); err != nil {
		return fmt.Errorf("clear logs: %w", err)
	}

	return nil
}

// FindLogs returns the newest log entries matching filter, newest first, reading only the file's tail.
func (s *Service) FindLogs(ctx context.Context, filter *model.LogFilter) ([]*model.Log, error) {
	file, err := os.Open(s.logPath)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	defer file.Close()

	// Unlike a SQL query, tailing the file needs a bound: an unlimited filter would read the whole log.
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultLogLimit
	}

	// Oversample in case many lines get filtered out, reading further back until the limit is met, the
	// start of the file is reached or maxTailLines is read.
	for count := limit * oversampleRate; ; count *= 2 {
		count = min(count, maxTailLines)

		if err = ctx.Err(); err != nil {
			return nil, err //nolint:wrapcheck // Cancellation passes through unwrapped.
		}

		lines, err := tailFile(file, count)
		if err != nil {
			return nil, err
		}

		logs := s.filterLogs(lines, filter, limit)
		if len(logs) >= limit || len(lines) < count || count == maxTailLines {
			return logs, nil
		}
	}
}

// filterLogs returns up to limit parsed lines matching filter, newest first.
func (s *Service) filterLogs(lines [][]byte, filter *model.LogFilter, limit int) []*model.Log {
	var logs []*model.Log

	for i := len(lines) - 1; i >= 0 && len(logs) < limit; i-- {
		if len(lines[i]) == 0 {
			continue
		}

		var log model.Log
		if err := json.Unmarshal(lines[i], &log); err != nil {
			s.logger.Debug().Err(err).Msg("Failed to parse log line")

			continue
		}

		if filter.Level != "" && log.Level != filter.Level {
			continue
		}

		if filter.TimeAfter != nil && !log.Time.After(*filter.TimeAfter) {
			continue
		}

		if filter.TimeBefore != nil && !log.Time.Before(*filter.TimeBefore) {
			continue
		}

		logs = append(logs, &log)
	}

	return logs
}

// tailFile returns the last lines of file. Blocks are read backwards and joined once at the end, so each byte
// is copied and counted once rather than on every block.
func tailFile(file *os.File, lines int) ([][]byte, error) {
	const readBlockSize = 64 * 1024

	fi, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}

	var blocks [][]byte

	newlines := 0

	for offset := fi.Size(); offset > 0 && newlines <= lines; {
		blockSize := min(offset, readBlockSize)
		offset -= blockSize

		block := make([]byte, blockSize)
		if _, err = file.ReadAt(block, offset); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("tail file: %w", err)
		}

		blocks = append(blocks, block)
		newlines += bytes.Count(block, []byte{'\n'})
	}

	slices.Reverse(blocks)

	allLines := bytes.Split(slices.Concat(blocks...), []byte{'\n'})
	if len(allLines) > lines {
		allLines = allLines[len(allLines)-lines:]
	}

	return allLines, nil
}
