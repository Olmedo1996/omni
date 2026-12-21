import { z } from 'zod';

/**
 * `?filter=` and `?view=` of a list (spec 0038 §4): a filter as JSON and the saved view it came
 * from. The router reads a JSON value in the address as an object, so a link typed or pasted by
 * hand comes back as one: it is turned into its text again. The pages check the filter itself.
 */
export const listSearch = {
  filter: z
    .preprocess((v) => (typeof v === 'object' && v !== null ? JSON.stringify(v) : v), z.string().max(16384))
    .optional()
    .catch(undefined),
  view: z.string().uuid().optional().catch(undefined),
};
