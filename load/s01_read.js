import { options as settings, run, summary, setup as authenticate } from './common.js';
export const options = settings;
export function setup() { return authenticate(); }
export default function (data) { run(false,data); }
export function handleSummary(data) { return summary(data); }
