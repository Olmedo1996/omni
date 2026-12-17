import { useController, useT } from '../use-controller';

export function Home() {
  const [c, s] = useController();
  const t = useT();
  if (!s.config) return null;
  const agents = s.config.agents.map((a) => a.name).join(', ');
  return (
    <section class="home">
      <h2 class="home-title">{s.config.welcome_title}</h2>
      {s.config.welcome_tagline && <p class="home-tagline">{s.config.welcome_tagline}</p>}
      <div class="card">
        <p class="card-status">
          <span class={s.config.online ? 'dot on' : 'dot'} aria-hidden="true" />
          {s.config.online ? t('header.online') : t('header.away')}
        </p>
        <p class="muted">{t(`reply.${s.config.reply_time}`)}</p>
        {agents && <p class="muted">{agents}</p>}
        <button type="button" class="btn primary wide" disabled={!!s.blocked} onClick={() => c.start()}>
          {t('home.start')}
        </button>
      </div>
    </section>
  );
}
