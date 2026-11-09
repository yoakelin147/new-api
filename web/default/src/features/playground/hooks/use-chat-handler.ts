/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { sendChatCompletion } from '../api'
import { MESSAGE_STATUS, ERROR_MESSAGES } from '../constants'
import {
  buildChatCompletionPayload,
  updateAssistantMessageWithError,
  updateLastAssistantMessage,
  processStreamingContent,
  finalizeMessage,
} from '../lib'
import type {
  Message,
  PlaygroundConfig,
  ParameterEnabled,
  ChatCompletionRequest,
} from '../types'
import { useStreamRequest } from './use-stream-request'

interface UseChatHandlerOptions {
  config: PlaygroundConfig
  parameterEnabled: ParameterEnabled
  onMessageUpdate: (updater: (prev: Message[]) => Message[]) => void
}

/**
 * Hook for handling chat message sending and receiving
 */
export function useChatHandler({
  config,
  parameterEnabled,
  onMessageUpdate,
}: UseChatHandlerOptions) {
  const { t } = useTranslation()
  const { sendStreamRequest, stopStream } = useStreamRequest()
  const [isGenerating, setIsGenerating] = useState(false)
  const requestVersion = useRef(0)
  const nonStreamingController = useRef<AbortController | null>(null)

  useEffect(
    () => () => {
      requestVersion.current += 1
      nonStreamingController.current?.abort()
      stopStream()
    },
    [stopStream]
  )

  // Handle stream update
  const handleStreamUpdate = useCallback(
    (type: 'reasoning' | 'content', chunk: string) => {
      onMessageUpdate((prev) =>
        updateLastAssistantMessage(prev, (message) => {
          if (message.status === MESSAGE_STATUS.ERROR) return message

          if (type === 'reasoning') {
            // Direct API reasoning_content
            return {
              ...message,
              reasoning: {
                content: (message.reasoning?.content || '') + chunk,
                duration: 0,
              },
              isReasoningStreaming: true,
              status: MESSAGE_STATUS.STREAMING,
            }
          }

          // Content streaming: handle <think> tags
          return {
            ...processStreamingContent(message, chunk),
            status: MESSAGE_STATUS.STREAMING,
          }
        })
      )
    },
    [onMessageUpdate]
  )

  // Handle stream complete
  const handleStreamComplete = useCallback(() => {
    onMessageUpdate((prev) =>
      updateLastAssistantMessage(prev, (message) =>
        message.status === MESSAGE_STATUS.COMPLETE ||
        message.status === MESSAGE_STATUS.ERROR
          ? message
          : { ...finalizeMessage(message), status: MESSAGE_STATUS.COMPLETE }
      )
    )
  }, [onMessageUpdate])

  // Handle stream error
  const handleStreamError = useCallback(
    (error: string, errorCode?: string) => {
      toast.error(error)
      onMessageUpdate((prev) =>
        updateAssistantMessageWithError(prev, error, errorCode)
      )
    },
    [onMessageUpdate]
  )

  const sendChat = useCallback(
    (messages: Message[]) => {
      if (isGenerating) return false
      let payload: ChatCompletionRequest
      try {
        payload = buildChatCompletionPayload(messages, config, parameterEnabled)
      } catch (error) {
        toast.error(
          t(
            error instanceof Error
              ? error.message
              : 'Custom parameters must be valid JSON.'
          )
        )
        return false
      }

      const version = ++requestVersion.current
      onMessageUpdate(() => messages)
      setIsGenerating(true)
      if (payload.stream) {
        sendStreamRequest(
          payload,
          (type, chunk) => {
            if (requestVersion.current === version)
              handleStreamUpdate(type, chunk)
          },
          () => {
            if (requestVersion.current !== version) return
            setIsGenerating(false)
            handleStreamComplete()
          },
          (error, code) => {
            if (requestVersion.current !== version) return
            setIsGenerating(false)
            handleStreamError(error, code)
          }
        )
      } else {
        const controller = new AbortController()
        nonStreamingController.current = controller
        void sendChatCompletion(payload, controller.signal)
          .then((response) => {
            if (requestVersion.current !== version || controller.signal.aborted)
              return
            const choice = response.choices?.[0]
            if (!choice) throw new Error(ERROR_MESSAGES.PARSE_ERROR)
            onMessageUpdate((prev) =>
              updateLastAssistantMessage(prev, (message) => ({
                ...finalizeMessage(
                  {
                    ...message,
                    versions: [
                      {
                        ...message.versions[0],
                        content: choice.message?.content || '',
                      },
                    ],
                  },
                  choice.message?.reasoning_content
                ),
                status: MESSAGE_STATUS.COMPLETE,
              }))
            )
          })
          .catch((error: unknown) => {
            if (requestVersion.current !== version || controller.signal.aborted)
              return
            const err = error as {
              response?: {
                data?: {
                  message?: string
                  error?: { message?: string; code?: string }
                }
              }
              message?: string
            }
            handleStreamError(
              err.response?.data?.error?.message ||
                err.response?.data?.message ||
                err.message ||
                ERROR_MESSAGES.API_REQUEST_ERROR,
              err.response?.data?.error?.code
            )
          })
          .finally(() => {
            if (requestVersion.current !== version) return
            nonStreamingController.current = null
            setIsGenerating(false)
          })
      }
      return true
    },
    [
      config,
      parameterEnabled,
      isGenerating,
      onMessageUpdate,
      sendStreamRequest,
      handleStreamUpdate,
      handleStreamComplete,
      handleStreamError,
      t,
    ]
  )

  // Stop generation
  const stopGeneration = useCallback(() => {
    requestVersion.current += 1
    nonStreamingController.current?.abort()
    nonStreamingController.current = null
    stopStream()
    setIsGenerating(false)
    onMessageUpdate((prev) =>
      updateLastAssistantMessage(prev, (message) =>
        message.status === MESSAGE_STATUS.LOADING ||
        message.status === MESSAGE_STATUS.STREAMING
          ? { ...finalizeMessage(message), status: MESSAGE_STATUS.COMPLETE }
          : message
      )
    )
  }, [stopStream, onMessageUpdate])

  return {
    sendChat,
    stopGeneration,
    isGenerating,
  }
}
