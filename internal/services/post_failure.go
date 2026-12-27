package services

import (
	"fmt"
	"time"

	"github.com/Laky-64/gologging"
)

const (
	maxPostAttempts = 5
	postRetryDelay  = 10 * time.Minute
)

type postFailure struct {
	channel  string
	postID   int
	attempts int
	retryAt  time.Time
}

func (f *postFailure) waiting(channel string, postID int) bool {
	return f.channel == channel && f.postID == postID && time.Now().Before(f.retryAt)
}

func (f *postFailure) record(channel string, postID int) bool {
	if f.channel != channel || f.postID != postID {
		*f = postFailure{channel: channel, postID: postID}
	}
	f.attempts++
	if f.attempts >= maxPostAttempts {
		gologging.Error(fmt.Sprintf("%s: post %d failed %d times, skipping it", channel, postID, f.attempts))
		return true
	}
	delay := postRetryDelay * time.Duration(f.attempts)
	f.retryAt = time.Now().Add(delay)
	gologging.Warn(fmt.Sprintf("%s: post %d failed (attempt %d of %d), retrying in %s", channel, postID, f.attempts, maxPostAttempts, delay))
	return false
}

func (s *Service) recordFailure(channel string, postID int) bool {
	skipped := s.failure.record(channel, postID)
	s.reportFailedStatus(s.failure, skipped)
	if skipped {
		s.failure = postFailure{}
	}
	return skipped
}
