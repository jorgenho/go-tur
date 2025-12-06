package enturapi

import "time"

type Departures struct {
	Data struct {
		Quay struct {
			Name           string `json:"name"`
			ID             string `json:"id"`
			EstimatedCalls []struct {
				ExpectedDepartureTime time.Time `json:"expectedDepartureTime"`
				AimedDepartureTime    time.Time `json:"aimedDepartureTime"`
				DestinationDisplay    struct {
					FrontText string `json:"frontText"`
				} `json:"destinationDisplay"`
				ServiceJourney struct {
					Line struct {
						PublicCode    string `json:"publicCode"`
						TransportMode string `json:"transportMode"`
					} `json:"line"`
				} `json:"serviceJourney"`
			} `json:"estimatedCalls"`
		} `json:"quay"`
	} `json:"data"`
}
