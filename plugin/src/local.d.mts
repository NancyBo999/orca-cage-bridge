import type { Code, Probe, Usage, Preview } from './protocol'
export function parseProjects(output:string):Awaited<ReturnType<Probe['list']>>
export function parsePreview(output:string,path:string):Preview|null
export function parseUsage(output:string):Usage
export function classify(code:number|string, stderr?:string):Code
export const localProbe: Probe
