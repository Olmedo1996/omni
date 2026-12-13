/** Joins the class names that are set; the dashboard has no class-merging dependency of its own. */
export function cx(...parts: (string | false | null | undefined)[]): string {
  return parts.filter(Boolean).join(' ');
}
