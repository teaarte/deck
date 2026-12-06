package x

import "time"

type S struct{}

func (s *S) tick() { _ = time.Now() }
