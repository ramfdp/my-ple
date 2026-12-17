<script lang="ts">
 import { locale, t as translate } from '$lib/i18n';
 import {taskStatus,revisionLabel,priorities,labelDate,type Task} from '$lib/workspace';
 let {tasks,onopen,onsort,sort,archived=false}:{archived?:boolean;tasks:Task[];onopen:(t:Task)=>void;onsort:(s:string)=>void;sort:string}=$props();
 class Cell {
  expanded = $state(false);
  clipped = $state(false);
 }
 function measure(node: HTMLElement, options: {cell: Cell; lines: number}) {
  const observer = new ResizeObserver(([entry]) => {
   options.cell.clipped = entry.contentRect.height > options.lines * parseFloat(getComputedStyle(node).lineHeight) + 0.5;
  });
  observer.observe(node);
  return { destroy: () => observer.disconnect() };
 }
</script>

{#snippet toggle(cell: Cell, label: string)}
 <button type="button" class="ws-toggle" aria-expanded={cell.expanded}
  aria-label={($locale==='en-GB' ? (cell.expanded?'Collapse ':'Expand ') : (cell.expanded?'Ringkas ':'Perluas ')) + label}
  onclick={()=>cell.expanded=!cell.expanded}>…</button>
{/snippet}

{#snippet textCell(task: Task, title: boolean)}
 {@const cell = new Cell()}
 {@const lines = title ? 3 : 2}
 <td class={title?'ws-title':'ws-project'}>
  {#if title}
   <button class="ws-link" class:ws-clipped={!cell.expanded} style:--lines={lines} onclick={()=>onopen(task)}>
    <span use:measure={{cell,lines}}>{task.title}</span>
   </button>
  {:else}
   <div class:ws-clipped={!cell.expanded} style:--lines={lines}>
    <span use:measure={{cell,lines}}>{task.jobName||'?'}</span>
   </div>
  {/if}
  {#if cell.clipped}{@render toggle(cell, title?$translate('Pekerjaan'):$translate('Project / Pekerjaan'))}{/if}
 </td>
{/snippet}

<div class="ws-scroll"><table class="ws-table ws-tasks"><thead><tr>
 <th><button onclick={()=>onsort('title')} aria-pressed={sort==='title'}>{$translate("Pekerjaan ↕")}</button></th><th>{$translate("Assignee")}</th><th>{$translate("Project / Pekerjaan")}</th><th>{$translate("Start")}</th><th><button onclick={()=>onsort('due')} aria-pressed={sort==='due'}>{$translate("Due ↕")}</button></th><th>{$translate("Status")}</th><th>{$translate("Revisi")}</th><th><button onclick={()=>onsort('priority')} aria-pressed={sort==='priority'}>{$translate("Priority ↕")}</button></th><th>{$translate("URL")}</th>{#if archived}<th><button onclick={()=>onsort('archived')} aria-pressed={sort==='archived'}>{$translate('Tanggal diarsipkan')}</button></th>{/if}<th>{$translate("Aksi")}</th>
 </tr></thead><tbody>{#each tasks as task (task.id)}
 {@const names = new Cell()}
 <tr>
 {@render textCell(task,true)}
 <td class="ws-names">
  {task.assignees[0]?.name||$translate('Belum ditugaskan')}{#if task.assignees.length>1}{#if names.expanded}, {task.assignees.slice(1).map(a=>a.name).join(', ')}{/if}
   {@render toggle(names,$translate('Assignee'))}
  {/if}
 </td>
 {@render textCell(task,false)}
 <td>{labelDate(task.startDate, $locale)}</td>
 <td>{labelDate(task.dueDate, $locale)}</td>
 <td><span class={'ws-status '+task.status}>{$translate(taskStatus(task))}{task.requiresQa&&task.status!=='DONE'?$translate(' · Butuh check QA'):''}</span></td>
 <td>{$translate(revisionLabel(task.revisionCount))}</td>
 <td>{$translate(priorities[task.priority])}</td>
 <td>{#if task.relatedUrl}<a class="ws-button" href={task.relatedUrl} target="_blank" rel="noopener noreferrer">{$translate("Buka ↗")}</a>{:else}—{/if}</td>{#if archived}<td>{task.archivedAt?new Date(task.archivedAt).toLocaleString($locale):'\u2014'}</td>{/if}<td><button onclick={()=>onopen(task)}>{task.canEdit?$translate('Edit'):$translate('Detail')}</button></td>
 </tr>{/each}</tbody></table></div>
