import { useEffect } from 'preact/hooks';

import { textOn } from '../shared/color';
import { Chat } from './components/chat';
import { Header } from './components/header';
import { Home } from './components/home';
import { Prechat } from './components/prechat';
import { useController, useT } from './use-controller';

export function App() {
  const [c, s] = useController();
  const t = useT();
  useEffect(() => {
    document.documentElement.lang = s.locale;
  }, [s.locale]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') c.close();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [c]);
  if (s.screen === 'waiting' || !s.config) return null;
  const style = { '--accent': s.config.color, '--on-accent': textOn(s.config.color) };
  return (
    <div class="widget" style={style}>
      <Header />
      {(s.blocked || s.error) && (
        <p class="alert" role="alert">
          {t(s.blocked ?? s.error ?? 'error.generic')}
        </p>
      )}
      <main class="body">
        {s.screen === 'home' && <Home />}
        {s.screen === 'prechat' && <Prechat />}
        {s.screen === 'chat' && <Chat />}
      </main>
    </div>
  );
}
