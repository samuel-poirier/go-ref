package events

type DataGeneratedEvent struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

type DataProcessedEvent struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}
