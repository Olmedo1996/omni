import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@omni/ui/components/alert-dialog';
import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { MoreHorizontalIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { useTranslateMessage } from '@/shared/i18n/message';

import { type SavedView, VIEW_NAME_MAX } from '../../domain/view';
import { useDeleteView, useUpdateView } from '../hooks/mutations';
import { errorMessage } from '../view-models/messages';

/** Whether the person may rename or delete a view: their own, or any as an admin. */
export function useCanManage(view: SavedView): boolean {
  const admin = useActiveTenant().data?.role === 'admin';
  return !view.shared || admin;
}

/** «Rename» and «Delete» of a view (spec 0038 §9). */
export function ViewMenu({
  view,
  onDeleted,
  className,
}: {
  view: SavedView;
  onDeleted?: () => void;
  className?: string;
}) {
  const { t } = useTranslation();
  const [renaming, setRenaming] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const remove = useDeleteView();
  const translate = useTranslateMessage();
  if (!useCanManage(view)) return null;
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            className={className}
            aria-label={t('attributes.views.menu', { name: view.name })}
          >
            <MoreHorizontalIcon aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => setRenaming(true)}>{t('attributes.views.rename')}</DropdownMenuItem>
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => {
              remove.reset();
              setDeleting(true);
            }}
          >
            {t('attributes.views.delete')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={renaming} onOpenChange={setRenaming}>
        <DialogContent closeLabel={t('attributes.views.cancel')}>
          <DialogTitle>{t('attributes.views.renameTitle')}</DialogTitle>
          <DialogDescription className="sr-only">{view.name}</DialogDescription>
          {renaming ? <RenameForm view={view} onDone={() => setRenaming(false)} /> : null}
        </DialogContent>
      </Dialog>
      <AlertDialog open={deleting} onOpenChange={setDeleting}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('attributes.views.deleteConfirm', { name: view.name })}</AlertDialogTitle>
            <AlertDialogDescription>
              {view.shared ? t('attributes.views.deleteShared') : t('attributes.views.deleteMine')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          {remove.error ? <FormError>{translate(errorMessage(remove.error))}</FormError> : null}
          <AlertDialogFooter>
            <AlertDialogCancel>{t('attributes.views.cancel')}</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={remove.isPending}
              onClick={() => remove.mutate(view.id, { onSuccess: () => onDeleted?.() })}
            >
              {t('attributes.views.deleteYes')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

function RenameForm({ view, onDone }: { view: SavedView; onDone: () => void }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [name, setName] = useState(view.name);
  const update = useUpdateView();
  const missing = name.trim() === '';
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (missing) return;
    update.mutate({ id: view.id, name: name.trim() }, { onSuccess: onDone });
  };
  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {update.error ? <FormError>{translate(errorMessage(update.error))}</FormError> : null}
      <TextField
        id="view-rename"
        label={t('attributes.views.name')}
        value={name}
        maxLength={VIEW_NAME_MAX}
        error={missing ? t('common.fieldErrors.required') : undefined}
        onChange={(e) => setName(e.target.value)}
      />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onDone}>
          {t('attributes.views.cancel')}
        </Button>
        <Button type="submit" disabled={update.isPending || missing}>
          {t('attributes.views.renameSave')}
        </Button>
      </div>
    </form>
  );
}
