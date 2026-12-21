import * as React from 'react';
import { AlertTriangle, X, Check, Trash2 } from 'lucide-react';
import { Dialog } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';

export interface ConfirmDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: React.ReactNode;
  description?: React.ReactNode;
  confirmLabel: React.ReactNode;
  cancelLabel?: React.ReactNode;
  onConfirm: () => void | Promise<void>;
  destructive?: boolean;
  busy?: boolean;
  children?: React.ReactNode;
}
export function ConfirmDialog({ open, onOpenChange, title, description, confirmLabel, cancelLabel = 'Cancel', onConfirm, destructive = true, busy = false, children }: ConfirmDialogProps) {
  return <Dialog.Root open={open} onOpenChange={(next, eventDetails) => { if (!busy && (next || eventDetails.reason !== 'outside-press')) onOpenChange(next); }}>
    <Dialog.Portal>
      <Dialog.Backdrop className="ui-dialog-backdrop" />
      <Dialog.Viewport className="ui-dialog-viewport">
        <Dialog.Popup className="ui-confirm-dialog">
          <div className="ui-confirm-heading"><span className={destructive ? 'ui-confirm-icon is-danger' : 'ui-confirm-icon'}><AlertTriangle size={18}/></span><div className="min-w-0"><Dialog.Title className="ui-dialog-title">{title}</Dialog.Title>{description && <Dialog.Description className="ui-dialog-description">{description}</Dialog.Description>}</div></div>
          {children && <div className="ui-confirm-body">{children}</div>}
          <div className="ui-dialog-actions"><Button type="button" variant="outline" disabled={busy} onClick={() => onOpenChange(false)}><X size={14}/>{cancelLabel}</Button><Button type="button" variant={destructive ? 'destructive' : 'default'} loading={busy} onClick={() => void onConfirm()}>{destructive?<Trash2 size={14}/>:<Check size={14}/ >}{confirmLabel}</Button></div>
        </Dialog.Popup>
      </Dialog.Viewport>
    </Dialog.Portal>
  </Dialog.Root>;
}
