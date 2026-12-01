import { api } from '$lib/api';

export const statuses = { TODO:'To Do', IN_PROGRESS:'In Progress', NEED_REVISION:'Need Revision', REVISION:'Revision', DONE:'Done' } as const;
export const priorities = { LOW:'Low', MEDIUM:'Medium', HIGH:'High', URGENT:'Urgent' } as const;
export type Status=keyof typeof statuses;
export type Priority=keyof typeof priorities;
export interface Member {id:string;name:string;avatarUrl:string}
export interface Workspace {id:number;name:string;canManage:boolean}
export interface WorkspaceJob {id:number;name:string;label?:string;isActive:boolean;role?:string}
export const qaStages={WAITING:'Menunggu QA',CHECKING:'Progress Checking',COMPLETE:'QA Validated'} as const;
export const revisionLabel=(count:number|null)=>count===null?'Belum tercatat':count>0?`revisi-${count}`:'—';
export const taskStatus=(task:Pick<Task,'status'|'qaStage'>)=>task.status==='DONE'?statuses.DONE:task.qaStage?qaStages[task.qaStage]:statuses[task.status];
export interface Task {
 revisionCount:number|null;
 archivedAt:string|null;canRestore:boolean;
 qaValidatedAt:string|null;qaValidatedBy:string|null;qaValidatedByName:string;
 requiresQa:boolean;qaStage:''|keyof typeof qaStages;canCheckQa:boolean;
 id:string;workspaceId:number;jobId:number|null;jobName:string;title:string;description:string;relatedUrl:string;
 startDate:string;dueDate:string;status:Status;priority:Priority;createdBy:string;createdAt:string;updatedAt:string;version:number;
 assignees:Member[];commentCount:number;canEdit:boolean;canDelete:boolean;
}
export interface TaskInput {requiresQa:boolean;qaStage:Task['qaStage'];requestId?:string;title:string;description:string;relatedUrl:string;jobId:number|null;startDate:string;dueDate:string;status:Status;priority:Priority;assigneeIds:string[];version:number}
export const quickReactions = [
 {key:'like',icon:'👍',en:'Thumbs-up',id:'Jempol'},
 {key:'foldedHands',icon:'🙏',en:'Folded hands',id:'Tangan terkatup'},
 {key:'magnifyingGlass',icon:'🔍',en:'Magnifying glass',id:'Kaca pembesar'},
 {key:'writingHand',icon:'✍️',en:'Writing hand',id:'Tangan menulis'}
] as const;
export const commentReactions = [...quickReactions, {key:'highFive',icon:'🙌',en:'High-five',id:'Tos'}] as const;
export interface Comment {avatarUrl:string;like:number;highFive:number;foldedHands:number;magnifyingGlass:number;writingHand:number;myReaction:string;id:string;userId:string;name:string;content:string;createdAt:string}
export interface Activity {id:string;taskId:string;actorName:string;action:string;field:string;oldValue:unknown;newValue:unknown;createdAt:string}
export interface Workload {member:Member;activeTaskCount:number;highPriorityCount:number;dueSoonCount:number;overdueCount:number;overlapCount:number;workloadScore:number;workloadLevel:'AVAILABLE'|'NORMAL'|'BUSY'|'OVERLOADED';tasks:Task[]}
export interface PageLine {origin?:number;authors?:{id:string;name:string}[];kind:'text'|'heading'|'bullet'|'check'|'link'|'bold'|'italic';text:string;checked:boolean;url?:string}
export interface Note {id:string;workspaceId:number;parentId:string|null;title:string;content:PageLine[];visibility:'PERSONAL'|'DIVISION'|'PUBLIC';createdBy:string;updatedAt:string;version:number;canEdit:boolean;canManage:boolean}
export type NoteInput=Pick<Note,'parentId'|'title'|'content'|'visibility'|'version'>;

export const today=()=>new Intl.DateTimeFormat('en-CA',{timeZone:'Asia/Jakarta',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date());
export const dateValue=(s:string)=>new Date(s+'T00:00:00Z');
export const dateString=(d:Date)=>d.toISOString().slice(0,10);
export const addDays=(s:string,n:number)=>{const d=dateValue(s);d.setUTCDate(d.getUTCDate()+n);return dateString(d)};
export const labelDate=(s:string, locale = 'id-ID')=>s?dateValue(s).toLocaleDateString(locale,{day:'numeric',month:'short',year:'numeric',timeZone:'UTC'}):locale==='en-GB'?'No date':'Tanpa tanggal';
export function period(anchor:string,scale:'week'|'month'){
 const d=dateValue(anchor);
 const start=scale==='month'?dateString(new Date(Date.UTC(d.getUTCFullYear(),d.getUTCMonth(),1))):addDays(anchor,-((d.getUTCDay()+6)%7));
 const end=scale==='month'?dateString(new Date(Date.UTC(d.getUTCFullYear(),d.getUTCMonth()+1,0))):addDays(start,6);
 const days:string[]=[];for(let day=start;day<=end;day=addDays(day,1))days.push(day);
 return {start,end,days};
}
export function taskSpan(t:Pick<Task,'startDate'|'dueDate'>,start:string,end:string){
 const a=t.startDate||t.dueDate,b=t.dueDate||t.startDate;
 if(!a||!b||a>end||b<start)return null;
 return {start:a<start?start:a,end:b>end?end:b};
}
export function taskInput(t:Task):TaskInput{return {requiresQa:t.requiresQa,qaStage:t.qaStage,title:t.title,description:t.description,relatedUrl:t.relatedUrl,jobId:t.jobId,startDate:t.startDate,dueDate:t.dueDate,status:t.status,priority:t.priority,assigneeIds:t.assignees.map(a=>a.id),version:t.version}}
export const updateTask=(id:string,input:Partial<TaskInput>)=>api<{task:Task}>('/work-items/'+id,{method:'PATCH',body:JSON.stringify(input)});
