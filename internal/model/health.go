package model

type HealthStatus struct {
	Status string `json:"status"`
}

type ReadinessStatus struct {
	Status   string `json:"status"`
	Postgres string `json:"postgres"`
	Redis    string `json:"redis"`
}
