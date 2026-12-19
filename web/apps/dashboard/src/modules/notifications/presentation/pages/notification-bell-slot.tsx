import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useContainer } from '@/shared/di/container-context';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { arrivals, sounds, titleWithCount } from '../../domain/notification';
import { BellButton } from '../components/bell-button';
import { usePreferences, useUnreadCount } from '../hooks/queries';
import { playTone } from '../hooks/sound';
import { NotificationCenter } from './notification-center';

loadLazyTexts();

/** Keeps "(3) " in front of whatever title the page sets. */
function useTitleCount(count: number) {
  useEffect(() => {
    const apply = () => {
      const next = titleWithCount(document.title, count);
      if (next !== document.title) document.title = next;
    };
    apply();
    const el = document.querySelector('title');
    if (!el) return;
    const observer = new MutationObserver(apply);
    observer.observe(el, { childList: true, characterData: true, subtree: true });
    return () => {
      observer.disconnect();
      document.title = titleWithCount(document.title, 0);
    };
  }, [count]);
}

/**
 * A short tone once per new unread notice that the person's sound settings cover (spec 0030 §9,
 * P6): only with the tab hidden unless "always". The first look only learns what is there.
 */
function useSound(count: number | undefined) {
  const c = useContainer();
  const prefs = usePreferences().data;
  const seen = useRef<Map<string, number> | null>(null);
  useEffect(() => {
    if (count === undefined || !prefs || prefs.sound.mode === 'off') return;
    let alive = true;
    void c.notifications
      .list('unread', null)
      .then((page) => {
        if (!alive) return;
        const { fresh, next } = arrivals(seen.current ?? new Map(), page.items);
        const first = seen.current === null;
        seen.current = next;
        if (first || !(document.hidden || prefs.sound.always)) return;
        if (fresh.some((n) => sounds(prefs.sound.mode, n.reason))) playTone();
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [count, prefs, c]);
}

/** The bell next to the profile (spec 0030 §9): count, title, sound, `g` `n`, and the center. */
export function NotificationBellSlot() {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const count = useUnreadCount().data;
  useTitleCount(count ?? 0);
  useSound(count);
  useEffect(() => {
    let armed = 0;
    const onKey = (e: KeyboardEvent) => {
      const el = e.target instanceof HTMLElement ? e.target : null;
      if (el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))) return;
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      if (e.key === 'g') {
        armed = Date.now();
        return;
      }
      if (e.key === 'n' && Date.now() - armed < 1000) {
        armed = 0;
        e.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  const label = count ? t('notifications.bell.labelUnread', { count }) : t('notifications.bell.label');
  return (
    <>
      <BellButton count={count ?? 0} label={label} onClick={() => setOpen(true)} />
      <NotificationCenter open={open} onOpenChange={setOpen} />
    </>
  );
}
