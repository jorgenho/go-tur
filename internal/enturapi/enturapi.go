package enturapi

import (
	"net/http"
	"time"
)

type Client struct {
	httpClient http.Client
}

const baseURL = "https://api.entur.io/journey-planner/v3/graphql"

func NewClient() Client {
	return Client{
		httpClient: http.Client{
			Timeout: time.Minute,
		},
	}
}
