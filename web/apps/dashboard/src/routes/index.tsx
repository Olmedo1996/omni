import { createFileRoute } from '@tanstack/react-router';

import { MeContainer } from '../features/me';

export const Route = createFileRoute('/')({
  component: MeContainer,
});
