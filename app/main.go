package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/ioutil"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

func ExecuteTool(name string, arguments string) string {
	if name == "Read" {
		var arguments_parsed map[string]interface{}

		err := json.Unmarshal([]byte(arguments), &arguments_parsed)
		if err != nil {
			fmt.Println("error:", err)
			return ""
		}

		file_path_interface, ok := arguments_parsed["file_path"]
		if !ok {
			return ""
		}

		file_path, isString := file_path_interface.(string)
		if !isString {
			return ""
		}

		data, err := ioutil.ReadFile(file_path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "An error ocurred reading the file")
		}

		// Split the file content into lines
		content := string(data)

		return content
	}
	return ""
}

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	baseUrl := os.Getenv("OPENROUTER_BASE_URL")
	model := "anthropic/claude-haiku-4.5"
	// Use local LM for test
	// apiKey := "EMPTY"
	// baseUrl := "http://100.80.20.2:4001/v1"
	// model := "meta-llama/Meta-Llama-3-70B-Instruct"
	if baseUrl == "" {
		baseUrl = "https://openrouter.ai/api/v1"
	}

	if apiKey == "" {
		panic("Env variable OPENROUTER_API_KEY not found")
	}

	// Tools
	ReadTool := openai.ChatCompletionToolUnionParam{
		OfFunction: &openai.ChatCompletionFunctionToolParam{
			Type: "function",
			Function: shared.FunctionDefinitionParam{
				Name:        "Read",
				Description: openai.String("Read and return the contents of a file"),
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"file_path": map[string]any{
							"type":        "string",
							"description": "The path to the file to read",
						},
					},
				},
			},
		},
	}

	// AGENT LOOP

	messages := []openai.ChatCompletionMessageParamUnion{
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(prompt),
				},
			},
		},
	}

	continue_loop := true

	for continue_loop {

		// Send Message

		client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model:    model,
				Messages: messages,
				Tools:    []openai.ChatCompletionToolUnionParam{ReadTool},
			},
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if len(resp.Choices) == 0 {
			panic("No choices in response")
		}

		// Extract the response and check for tools_calls
		choice_one := resp.Choices[0]

		// Add assistant message to conversation history
		var assistantMessage openai.ChatCompletionMessageParamUnion
		if len(choice_one.Message.ToolCalls) > 0 {
			toolCallParams := make([]openai.ChatCompletionMessageToolCallUnionParam, len(choice_one.Message.ToolCalls))
			for i, tc := range choice_one.Message.ToolCalls {
				tcFunc := tc.Function
				toolCallParams[i] = openai.ChatCompletionMessageToolCallUnionParam{
					OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
						ID:   tc.ID,
						Type: "function",
						Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
							Name:      tcFunc.Name,
							Arguments: tcFunc.Arguments,
						},
					},
				}
			}
			assistantMessage.OfAssistant = &openai.ChatCompletionAssistantMessageParam{
				ToolCalls: toolCallParams,
			}
		} else {
			assistantMessage.OfAssistant = &openai.ChatCompletionAssistantMessageParam{
				Content: openai.ChatCompletionAssistantMessageParamContentUnion{
					OfString: openai.String(choice_one.Message.Content),
				},
			}
		}
		messages = append(messages, assistantMessage)

		tools_calls := choice_one.Message.ToolCalls

		if len(tools_calls) == 0 {
			continue_loop = false
			fmt.Print(choice_one.Message.Content)
		} else {
			fmt.Fprintln(os.Stderr, "------------------------------------------------")
			fmt.Fprintln(os.Stderr, choice_one.Message.Content)
			for _, t := range tools_calls {
				name := t.Function.Name
				arguments := t.Function.Arguments
				fmt.Fprintln(os.Stderr, name)
				fmt.Fprintln(os.Stderr, arguments)
				content := ExecuteTool(name, arguments)

				// Add the result of the tool in the messages
				messages = append(messages,
					openai.ChatCompletionMessageParamUnion{
						OfTool: &openai.ChatCompletionToolMessageParam{
							Content: openai.ChatCompletionToolMessageParamContentUnion{
								OfString: openai.String(content),
							},
							ToolCallID: t.ID,
						},
					})
			}
		}
	}
}
