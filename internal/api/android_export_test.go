package api

import "time"

// AndroidScheduleTick runs the schedule check of the phone's templates once.
func (s *Service) AndroidScheduleTick(now time.Time) { s.androidScheduleTick(now) }
