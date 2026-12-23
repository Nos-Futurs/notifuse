package domain

import "time"

type StepReport struct {
	AutomationID string                 `json:"automation_id"`
	Since        *time.Time             `json:"since,omitempty"`
	Until        *time.Time             `json:"until,omitempty"`
	Nodes        map[string]*StepCounts `json:"nodes"`
}

type StepCounts struct {
	NodeType       NodeType         `json:"node_type"`
	Visits         int64            `json:"visits"`
	Completed      int64            `json:"completed"`
	FailedAttempts int64            `json:"failed_attempts"`
	FailedJourneys int64            `json:"failed_journeys"`
	Errors         int64            `json:"errors"`
	Skipped        int64            `json:"skipped"`
	InProgress     int64            `json:"in_progress"`
	Waiting        int64            `json:"waiting"`
	Retrying       int64            `json:"retrying"`
	Branches       map[string]int64 `json:"branches"`
	SkipReasons    map[string]int64 `json:"skip_reasons"`
	Email          *StepMail        `json:"email,omitempty"`
}

type StepMail struct {
	Executions    int64 `json:"executions"`
	Queued        int64 `json:"queued"`
	NotSent       int64 `json:"not_sent"`
	Sent          int64 `json:"sent"`
	Delivered     int64 `json:"delivered"`
	Opened        int64 `json:"opened"`
	OpensTracked  int64 `json:"opens_tracked"`
	Clicked       int64 `json:"clicked"`
	ClicksTracked int64 `json:"clicks_tracked"`
	Failed        int64 `json:"failed"`
	Bounced       int64 `json:"bounced"`
	Complained    int64 `json:"complained"`
	Unsubscribed  int64 `json:"unsubscribed"`
}
