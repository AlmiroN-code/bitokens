package vllm

import (
	"github.com/bytedance/sonic"
	providerUtils "github.com/maximhq/bifrost/core/providers/utils"
	schemas "github.com/maximhq/bifrost/core/schemas"
)

func HandleVLLMResponse[T any](responseBody []byte, response *T, requestBody []byte, sendBackRawRequest bool, sendBackRawResponse bool) (rawRequest interface{}, rawResponse interface{}, bifrostErr *schemas.BifrostError) {
	var errorResp schemas.BifrostError
	rawRequest, rawResponse, bifrostErr = providerUtils.HandleProviderResponse(responseBody, response, requestBody, sendBackRawRequest, sendBackRawResponse)
	if bifrostErr != nil {
		return rawRequest, rawResponse, bifrostErr
	}
	if err := sonic.Unmarshal(responseBody, &errorResp); err == nil && errorResp.Error != nil && errorResp.Error.Message != "" {
		return rawRequest, rawResponse, &errorResp
	}
	return rawRequest, rawResponse, nil
}

// vllmStopSequenceFromStopReason copies vLLM's matched stop string from stop_reason into
// stop_sequence, so clients read the match from the same field on every provider. An integer
// stop token id is left in stop_reason only.
func vllmStopSequenceFromStopReason(response *schemas.BifrostChatResponse) *schemas.BifrostChatResponse {
	if response == nil {
		return response
	}
	for i := range response.Choices {
		choice := &response.Choices[i]
		if choice.StopSequence != nil || choice.FinishReason == nil || *choice.FinishReason != string(schemas.BifrostFinishReasonStop) {
			continue
		}
		if matched := choice.StopReason.String(); matched != "" {
			choice.StopSequence = &matched
			if choice.ChatNonStreamResponseChoice != nil {
				choice.StopString = choice.StopSequence
			}
		}
	}
	return response
}
