// Where browser pushes stand in this browser (spec 0030 §4, §9).
export type PushState = 'loading' | 'unsupported' | 'not-configured' | 'denied' | 'off' | 'on';
export type PushProblem = 'not-configured' | 'denied' | 'failed' | null;
