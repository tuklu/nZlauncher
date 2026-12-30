// Package understand asks a language model on this machine to say a sentence
// the way the blocks know it. It only ever returns words, never a command.
package understand

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const patience = 2 * time.Minute // a cold model on a slow machine

const instructions = `You translate what a person says into a command for a Linux launcher. These are all the commands it has, one per line. Numbers, durations and names in them can be changed.

%s

First work out what the person wants to happen on their computer, whatever the language and however it is misspelt. Then answer with the one command that does it, copied from the list. If no command does it, answer with an empty command: a wrong command is worse than none.

"its too loud" -> {"command": "volume down"}
"awaaz band karo" -> {"command": "volume mute"}
"tell me a joke" -> {"command": ""}`

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Reword is what q means as one of the known sentences, "" when the model
// finds none. model may be empty for the first one the server has.
func Reword(url, model, q string, known []string) (string, error) {
	client := &http.Client{Timeout: patience}
	url = strings.TrimSuffix(url, "/")
	if model == "" {
		var err error
		if model, err = firstModel(client, url); err != nil {
			return "", err
		}
	}
	body, err := json.Marshal(map[string]any{
		"model":       model,
		"temperature": 0,
		"messages": []message{
			{"system", fmt.Sprintf(instructions, strings.Join(known, "\n"))},
			{"user", q},
		},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{
			"name": "command", "strict": true,
			"schema": map[string]any{
				"type": "object", "required": []string{"command"}, "additionalProperties": false,
				"properties": map[string]any{"command": map[string]any{"type": "string"}},
			},
		}},
	})
	if err != nil {
		return "", err
	}
	resp, err := client.Post(url+"/chat/completions", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	var answer struct {
		Choices []struct{ Message message }
	}
	if err := read(resp, &answer); err != nil {
		return "", err
	}
	if len(answer.Choices) == 0 {
		return "", errors.New("the model gave no answer")
	}
	var said struct{ Command string }
	if err := json.Unmarshal([]byte(answer.Choices[0].Message.Content), &said); err != nil {
		return "", fmt.Errorf("the model did not answer in the form asked for: %w", err)
	}
	return strings.TrimSpace(said.Command), nil
}

func firstModel(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url + "/models")
	if err != nil {
		return "", err
	}
	var models struct{ Data []struct{ ID string } }
	if err := read(resp, &models); err != nil {
		return "", err
	}
	if len(models.Data) == 0 {
		return "", errors.New("no model is installed, `ollama pull` gets one")
	}
	return models.Data[0].ID, nil
}

func read(resp *http.Response, into any) error {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the model server says %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(into)
}
