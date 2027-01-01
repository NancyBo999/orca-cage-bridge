import type { Code, Probe } from './protocol'
export function parseProjects(output:string):Awaited<ReturnType<Probe['list']>>
export function classify(code:number|string, stderr?:string):Code
export const localProbe: Probe
