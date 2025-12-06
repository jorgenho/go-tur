package enturapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
)

func (c *Client) GetDepartures(quayId string) (Departures, error) {
	fullUrl := baseURL

	query := fmt.Sprintf(`
    query {
        quay(id: "%s") {
            name
            id
            estimatedCalls(numberOfDepartures: 20, whiteListedModes: [bus]) {
                expectedDepartureTime     
                aimedDepartureTime
                destinationDisplay {
                    frontText
                }
                serviceJourney {
                    line {
                        publicCode
                        transportMode
                    }
                }
            }
        }
    }
`, quayId)

	body := map[string]string{
		"query": query,
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}

	req, err := http.NewRequest("POST", fullUrl, bytes.NewBuffer(jsonBody))

	if err != nil {
		return Departures{}, err
	}

	req.Header.Set("ET-Client-Name", "busscli-jorgenho")
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)

	if err != nil {
		return Departures{}, err
	}

	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Departures{}, err
	}

	departures := Departures{}

	err = json.Unmarshal(data, &departures)
	if err != nil {
		log.Println("Error unmarshaling response:", err)
		return Departures{}, err
	}

	return departures, nil
}
