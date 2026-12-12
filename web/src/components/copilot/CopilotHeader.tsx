import React from 'react';
import { AiCopilotHeader } from '@tokeny/ui';
import { formatRelativeTime, type CopilotSession } from '../../lib/copilotSessions';

export interface CopilotHeaderProps {
  sessions: CopilotSession[];
  activeId: string;
  streaming: boolean;
  /** BYOK only: the gear opens the model key settings; a dot marks a missing key. */
  showSettings: boolean;
  settingsOpen: boolean;
  needsSetup: boolean;
  docked: boolean;
  /** Hide dock toggle on narrow/mobile viewports where floating centered sheet is enforced. */
  showDockToggle?: boolean;
  onSwitch: (id: string) => void;
  onCreate: () => void;
  onDelete: (id: string) => void;
  onRename: (id: string, title: string) => void;
  onClear: () => void;
  onToggleSettings: () => void;
  onToggleDock: () => void;
  onClose: () => void;
}

export const CopilotHeader: React.FC<CopilotHeaderProps> = ({
  sessions,
  activeId,
  streaming,
  showSettings,
  settingsOpen,
  needsSetup,
  docked,
  showDockToggle = true,
  onSwitch,
  onCreate,
  onDelete,
  onRename,
  onClear,
  onToggleSettings,
  onToggleDock,
  onClose,
}) => (
  <AiCopilotHeader
    sessions={sessions.map((s) => ({
      id: s.id,
      title: s.title,
      updatedAt: formatRelativeTime(s.updatedAt),
    }))}
    activeSessionId={activeId}
    streaming={streaming}
    docked={docked}
    hideDockToggle={!showDockToggle}
    showSettings={showSettings}
    settingsOpen={settingsOpen}
    needsSetup={needsSetup}
    onSwitchSession={onSwitch}
    onCreateSession={onCreate}
    onRenameSession={onRename}
    onDeleteSession={onDelete}
    onClearMessages={onClear}
    onToggleSettings={onToggleSettings}
    onToggleDock={onToggleDock}
    onClose={onClose}
  />
);
