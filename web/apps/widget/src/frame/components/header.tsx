import { useState } from 'preact/hooks';

import { useController, useT } from '../use-controller';

export function Header() {
  const [c, s] = useController();
  const t = useT();
  const [menu, setMenu] = useState(false);
  const [confirm, setConfirm] = useState(false);
  if (!s.config) return null;
  const canEnd =
    s.config.end_conversation && s.screen === 'chat' && !!s.conversation && !s.conversation.resolved && !s.blocked;
  return (
    <header class="hd">
      <div class="hd-text">
        <h1 class="hd-name">{s.config.inbox_name}</h1>
        <p class="hd-status">
          <span class={s.config.online ? 'dot on' : 'dot'} aria-hidden="true" />
          {s.config.online ? t('header.online') : t(`reply.${s.config.reply_time}`)}
        </p>
      </div>
      {canEnd && (
        <div class="menu">
          <button
            type="button"
            class="icon"
            aria-label={t('header.menu')}
            aria-haspopup="true"
            aria-expanded={menu}
            onClick={() => {
              setMenu(!menu);
              setConfirm(false);
            }}
          >
            <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" fill="currentColor">
              <circle cx="12" cy="5" r="2" />
              <circle cx="12" cy="12" r="2" />
              <circle cx="12" cy="19" r="2" />
            </svg>
          </button>
          {menu && (
            <div class="menu-pop">
              {confirm ? (
                <>
                  <p>{t('chat.endConfirm')}</p>
                  <div class="row">
                    <button type="button" class="btn ghost" onClick={() => setMenu(false)}>
                      {t('chat.endNo')}
                    </button>
                    <button
                      type="button"
                      class="btn danger"
                      onClick={() => {
                        setMenu(false);
                        void c.endConversation();
                      }}
                    >
                      {t('chat.endYes')}
                    </button>
                  </div>
                </>
              ) : (
                <button type="button" class="menu-item" onClick={() => setConfirm(true)}>
                  {t('chat.end')}
                </button>
              )}
            </div>
          )}
        </div>
      )}
      <button type="button" class="icon" aria-label={t('header.close')} onClick={() => c.close()}>
        <svg
          viewBox="0 0 24 24"
          width="20"
          height="20"
          aria-hidden="true"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
        >
          <path d="M6 6l12 12M18 6L6 18" />
        </svg>
      </button>
    </header>
  );
}
