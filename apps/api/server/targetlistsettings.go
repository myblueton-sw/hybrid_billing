package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/targetlists"
)

var targetListSettings = []AccessSetting{
	{"target_list_max_targets", "target-list-max-targets", "targets", 100000, 1, 1000000, func(s *AccessSettings) *int { return &s.TargetListMax }},
	{"target_list_change_ids", "target-list-change-ids", "targets", 500, 1, 5000, func(s *AccessSettings) *int { return &s.TargetListChange }},
	{"target_list_open_per_owner", "target-list-open-per-owner", "lists", 3, 1, 50, func(s *AccessSettings) *int { return &s.TargetListOpen }},
	{"target_list_capacity", "target-list-capacity", "targets", 1000000, 1, 20000000, func(s *AccessSettings) *int { return &s.TargetListCapacity }},
	{"target_list_minutes", "target-list-minutes", "minutes", 30, 5, 1440, func(s *AccessSettings) *int { return &s.TargetListMinutes }},
}

func TargetListSettingList() []AccessSetting {
	return append([]AccessSetting(nil), targetListSettings...)
}

func (s AccessSettings) targetListLimits() targetlists.Limits {
	return targetlists.Limits{MaxTargets: s.TargetListMax, MaxChange: s.TargetListChange, OpenPer: s.TargetListOpen, Capacity: s.TargetListCapacity,
		Lifetime: time.Duration(s.TargetListMinutes) * time.Minute}
}
