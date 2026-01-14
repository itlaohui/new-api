package service

import (
	"encoding/json"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// cacheControlEphemeral 是 Claude API 的缓存控制标记
var cacheControlEphemeral = json.RawMessage(`{"type":"ephemeral"}`)

// ApplyClaudePromptCache 为 Claude 请求应用 prompt 缓存标记
// 参数：
//   - request: Claude 请求
//   - userId: 用户 ID
//   - tokenId: Token ID
//   - enableUserIsolation: 是否启用用户隔离
//
// 返回：处理后的请求（原地修改）
func ApplyClaudePromptCache(request *dto.ClaudeRequest, userId int, tokenId int, enableUserIsolation bool) {
	if request == nil {
		return
	}

	// 1. 处理 system prompt
	if request.System != nil {
		request.System = processSystemForCache(request.System, userId, tokenId, enableUserIsolation)
	}

	// 2. 处理消息历史 - 在最后一条 user 消息之前的位置添加缓存标记
	if len(request.Messages) > 0 {
		request.Messages = applyCacheControlToMessages(request.Messages)
	}
}

// processSystemForCache 处理 system prompt，添加用户隔离前缀和缓存控制
func processSystemForCache(system any, userId int, tokenId int, enableUserIsolation bool) any {
	if system == nil {
		return nil
	}

	// 将 system 转换为数组格式
	var systemMessages []dto.ClaudeMediaMessage

	switch s := system.(type) {
	case string:
		// 字符串格式的 system prompt
		if s == "" {
			return system
		}
		content := s
		if enableUserIsolation {
			content = generateUserIsolationPrefix(userId, tokenId) + s
		}
		systemMessages = []dto.ClaudeMediaMessage{
			{
				Type:         "text",
				Text:         common.GetPointer(content),
				CacheControl: cacheControlEphemeral,
			},
		}
	case []dto.ClaudeMediaMessage:
		// 已经是数组格式
		if len(s) == 0 {
			return system
		}
		systemMessages = make([]dto.ClaudeMediaMessage, len(s))
		copy(systemMessages, s)

		// 如果启用用户隔离，在第一个文本消息前添加前缀
		if enableUserIsolation {
			prefix := generateUserIsolationPrefix(userId, tokenId)
			for i := range systemMessages {
				if systemMessages[i].Type == "text" && systemMessages[i].Text != nil {
					newText := prefix + *systemMessages[i].Text
					systemMessages[i].Text = &newText
					break
				}
			}
		}

		// 为最后一个消息添加缓存控制
		if len(systemMessages) > 0 {
			systemMessages[len(systemMessages)-1].CacheControl = cacheControlEphemeral
		}
	default:
		// 尝试转换为 []dto.ClaudeMediaMessage
		mediaMessages, err := common.Any2Type[[]dto.ClaudeMediaMessage](system)
		if err != nil || len(mediaMessages) == 0 {
			return system
		}
		return processSystemForCache(mediaMessages, userId, tokenId, enableUserIsolation)
	}

	return systemMessages
}

// generateUserIsolationPrefix 生成用户隔离前缀
func generateUserIsolationPrefix(userId int, tokenId int) string {
	return fmt.Sprintf("[cache_isolation:u%d:t%d]\n", userId, tokenId)
}

// applyCacheControlToMessages 为消息历史添加缓存控制
// 策略：在最后一条 user 消息之前的 assistant/user 消息处添加缓存标记
func applyCacheControlToMessages(messages []dto.ClaudeMessage) []dto.ClaudeMessage {
	if len(messages) < 2 {
		return messages
	}

	// 找到最后一条 user 消息的索引
	lastUserIdx := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			lastUserIdx = i
			break
		}
	}

	// 如果没有找到 user 消息，或者只有一条 user 消息，不添加缓存
	if lastUserIdx <= 0 {
		return messages
	}

	// 在最后一条 user 消息之前的消息添加缓存标记
	targetIdx := lastUserIdx - 1
	if targetIdx < 0 {
		return messages
	}

	// 为目标消息添加缓存控制
	messages[targetIdx] = addCacheControlToMessage(messages[targetIdx])

	return messages
}

// addCacheControlToMessage 为单条消息添加缓存控制
func addCacheControlToMessage(message dto.ClaudeMessage) dto.ClaudeMessage {
	// 如果内容是字符串，转换为数组格式
	if message.IsStringContent() {
		content := message.GetStringContent()
		message.Content = []dto.ClaudeMediaMessage{
			{
				Type:         "text",
				Text:         common.GetPointer(content),
				CacheControl: cacheControlEphemeral,
			},
		}
		return message
	}

	// 如果内容是数组格式，为最后一个元素添加缓存控制
	content, err := message.ParseContent()
	if err != nil || len(content) == 0 {
		return message
	}

	// 复制内容以避免修改原始数据
	newContent := make([]dto.ClaudeMediaMessage, len(content))
	copy(newContent, content)

	// 为最后一个元素添加缓存控制
	newContent[len(newContent)-1].CacheControl = cacheControlEphemeral
	message.Content = newContent

	return message
}
