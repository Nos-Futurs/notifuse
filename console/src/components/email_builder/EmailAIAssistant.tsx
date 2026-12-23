import { useLingui } from "@lingui/react/macro";
import { message } from "antd";
import { Wand2 } from "lucide-react";
import { useAIAssistant, AIAssistantChat } from "../ai-assistant";
import type { AIAssistantConfig, ToolHandler } from "../ai-assistant";
import type { Workspace } from "../../services/api/workspace";
import type { EmailBlock, MJMLComponentType } from "./types";
import { EmailBlockClass } from "./EmailBlockClass";
import {
  EMAIL_AI_TOOLS,
  TOOL_NAMES,
  serializeEmailTree,
  type EmailAIAgentCallbacks,
} from "./email-ai-tools";
import { EMAIL_AI_SYSTEM_PROMPT } from "./email-ai-system-prompt";

import { categoryInstructions, keepFooter } from "./categoryInstructions";
interface EmailAIAssistantProps {
  category?: string;
  workspace: Workspace;
  callbacks: EmailAIAgentCallbacks;
  currentSubject?: string;
  currentPreviewText?: string;
  onUpdateSubject?: (subject: string) => void;
  onUpdatePreviewText?: (preview: string) => void;
  // Validates the current email after the assistant edits it (e.g. compiles MJML)
  // and reports any errors so they can be surfaced instead of a silent broken result.
  validateOnComplete?: () => Promise<{ ok: boolean; errorText?: string }>;
  hidden?: boolean;
}

export function EmailAIAssistant({
  category,
  workspace,
  callbacks,
  currentSubject,
  currentPreviewText,
  onUpdateSubject,
  onUpdatePreviewText,
  validateOnComplete,
  hidden = false,
}: EmailAIAssistantProps) {
  const { t } = useLingui();
  const config: AIAssistantConfig = {
    title: t`AI Email Designer`,
    icon: <Wand2 size={18} />,
    iconButton: <Wand2 size={24} />,
    iconLarge: <Wand2 size={32} />,
    iconColor: "#764ba2",
    avatarColor: "#764ba2",
    placeholder: t`Describe the email you want to create`,
    // Kept at 8192: this is sent as max_tokens to every provider, and some reasoning
    // models (e.g. DeepSeek-reasoner) hard-cap output at 8192 and 400 on higher values.
    // When reasoning still exhausts the budget the backend flags `truncated` and the
    // user is told to lower the reasoning effort rather than the request silently failing.
    maxTokens: 8192,
    notConfiguredGradient: "linear-gradient(135deg, #667eea 0%, #764ba2 100%)",
  };

  const buildSystemPrompt = () => {
    let systemPrompt =
      EMAIL_AI_SYSTEM_PROMPT + "\n" + categoryInstructions(category);

    const currentTree = callbacks.getEmailTree();
    if (currentTree) {
      systemPrompt += `\n\n## Current Email Structure\n\n${serializeEmailTree(currentTree)}`;
    }
    if (currentSubject) {
      systemPrompt += `\n\nCurrent subject: "${currentSubject}"`;
    }
    if (currentPreviewText) {
      systemPrompt += `\nCurrent preview text: "${currentPreviewText}"`;
    }

    return systemPrompt;
  };

  const toolHandlers = new Map<string, ToolHandler>([
    [
      TOOL_NAMES.UPDATE_BLOCK,
      (event, insert) => {
        const input = event.tool_input as {
          blockId: string;
          updates: Partial<EmailBlock>;
        };
        if (!input?.blockId || !input?.updates) return;
        callbacks.onUpdateBlock(input.blockId, input.updates);
        insert(
          t`Block updated` + " · " + input.blockId,
          TOOL_NAMES.UPDATE_BLOCK,
        );
        message.success(t`Block updated`);
      },
    ],
    [
      TOOL_NAMES.ADD_BLOCK,
      (event, insert) => {
        const input = event.tool_input as {
          parentId: string;
          blockType: MJMLComponentType;
          position?: number;
          content?: string;
          attributes?: Record<string, unknown>;
        };
        if (!input?.parentId || !input?.blockType) return;
        callbacks.onAddBlock(
          input.parentId,
          input.blockType,
          input.position,
          input.content,
          input.attributes,
        );
        insert(t`Block added` + " · " + input.blockType, TOOL_NAMES.ADD_BLOCK);
        message.success(t`Block added`);
      },
    ],
    [
      TOOL_NAMES.DELETE_BLOCK,
      (event, insert) => {
        const input = event.tool_input as { blockId: string };
        if (!input?.blockId) return;
        callbacks.onDeleteBlock(input.blockId);
        insert(
          t`Block deleted` + " · " + input.blockId,
          TOOL_NAMES.DELETE_BLOCK,
        );
        message.success(t`Block deleted`);
      },
    ],
    [
      TOOL_NAMES.MOVE_BLOCK,
      (event, insert) => {
        const input = event.tool_input as {
          blockId: string;
          newParentId: string;
          position: number;
        };
        if (
          !input?.blockId ||
          !input?.newParentId ||
          input?.position === undefined
        )
          return;
        callbacks.onMoveBlock(input.blockId, input.newParentId, input.position);
        insert(t`Block moved` + " · " + input.blockId, TOOL_NAMES.MOVE_BLOCK);
        message.success(t`Block moved`);
      },
    ],
    [
      TOOL_NAMES.SELECT_BLOCK,
      (event, insert) => {
        const input = event.tool_input as { blockId: string };
        if (!input?.blockId) return;
        callbacks.onSelectBlock(input.blockId);
        insert(
          t`Block selected` + " · " + input.blockId,
          TOOL_NAMES.SELECT_BLOCK,
        );
      },
    ],
    [
      TOOL_NAMES.SET_EMAIL_TREE,
      (event, insert) => {
        const input = event.tool_input as { tree: EmailBlock };
        if (!input?.tree) return;

        const errors = EmailBlockClass.validateStructure(input.tree);
        if (errors.length > 0) {
          insert(
            t`Invalid email structure` + " · " + errors.join(", "),
            TOOL_NAMES.SET_EMAIL_TREE,
          );
          message.error(t`Invalid email structure`);
          return;
        }

        const treeWithNewIds = EmailBlockClass.regenerateIds(
          keepFooter(category, input.tree, callbacks.getEmailTree()),
        );
        callbacks.setEmailTree(treeWithNewIds);
        insert(t`Email template updated`, TOOL_NAMES.SET_EMAIL_TREE);
        message.success(t`Email template updated`);
      },
    ],
    [
      TOOL_NAMES.UPDATE_EMAIL_METADATA,
      (event, insert) => {
        const input = event.tool_input as {
          subject?: string;
          preview_text?: string;
        };
        if (!input) return;

        const updates: string[] = [];
        if (input.subject && onUpdateSubject) {
          onUpdateSubject(input.subject);
          updates.push(t`Subject updated`);
        }
        if (input.preview_text && onUpdatePreviewText) {
          onUpdatePreviewText(input.preview_text);
          updates.push(t`Preview text updated`);
        }

        if (updates.length > 0) {
          insert(updates.join(" · "), TOOL_NAMES.UPDATE_EMAIL_METADATA);
          message.success(updates.join(" · "));
        }
      },
    ],
  ]);

  const assistant = useAIAssistant({
    workspace,
    config,
    summarizeEdits: true,
    tools: EMAIL_AI_TOOLS,
    toolHandlers,
    buildSystemPrompt,
    validateOnComplete,
  });

  return (
    <AIAssistantChat
      {...assistant}
      workspace={workspace}
      config={config}
      hidden={hidden}
      chatBoxTop={116}
    />
  );
}
