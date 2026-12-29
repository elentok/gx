#!/usr/bin/env python3
# pyright: basic
"""Save each done implement ticket's numbers while their data still exists, and compare them.

Run: python3 -I scripts/compare-implement-tickets.py [OLD_REVISION NEW_REVISION]
Reads the gx project's tickets, Claude Code transcripts and `gx check` records, and updates
<data>/docs/gx/compare-implement-tickets.json. A saved row is never dropped. With two git
revisions it then reports the tickets before and after the implement skill of the new one.
"""
import argparse,glob,hashlib,importlib.util,json,os,random,re,subprocess,sys,tempfile
from typing import Any

# Older tickets ran on text the comparison does not cover.
SINCE='2026-12-21'
SAVED_NAME='compare-implement-tickets.json'
SKILL_PREFIX='Base directory for this skill'
EDIT_TOOLS=('Edit','Write','MultiEdit','NotebookEdit')
SKILL_FILE='skills/gx-implement/SKILL.md'
# The guidance files a ticket opens only when it needs them.
OTHER_FILES=('.ai/index.md','skills/gx-local-tracker.md','skills/gx-test-guidelines/SKILL.md')
# From the first-call difference between a long and a short skill text; an estimate.
TOKEN_CHARS=2.83
# Only texts with this fork point are comparable with the ones that came after.
OLD_FORK_POINT='105K'
# Both sides must run on one model.
MODEL='claude-sonnet-5-6'
SMALL_SIDE=200
MIN_EPICS=10
RESAMPLES=4000
# An edit of one of these files is not the start of the product work.
SCRATCH=re.compile(r'scratchpad|^/tmp|/private/tmp|/\.claude/')

def load_authoring_cost():
    spec=importlib.util.spec_from_file_location('authoring_cost',os.path.join(os.path.dirname(os.path.abspath(__file__)),'authoring-cost.py'))
    assert spec and spec.loader
    module=importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module

AUTHORING=load_authoring_cost()

def data_dir():
    """As config.Dirs.DataDir: a relative XDG_DATA_HOME is ignored."""
    base=os.environ.get('XDG_DATA_HOME','')
    if not os.path.isabs(base):
        base=os.path.join(os.environ['HOME'],'.local','share')
    return os.path.join(base,'gx')

# ---- reading

def scalar(frontmatter,key):
    m=re.search(r'^%s:[ \t]*(.*)$'%key,frontmatter,re.M)
    return m.group(1).strip().strip('"\'') if m else ''

def read_store(data):
    """Every ticket of the gx project, by "epic/id"."""
    store=os.path.join(glob.escape(data),'tickets','gx')
    paths=glob.glob(store+'/*/issues/*.md')+glob.glob(store+'/.archive/**/issues/*.md',recursive=True)
    tickets={}
    for path in paths:
        with open(path,errors='replace') as f:
            text=f.read()
        m=re.match(r'---\n(.*?\n)---\n',text,re.S)
        if not m:
            continue
        fm=m.group(1)
        ids=re.search(r'^session_ids:\n((?:[ \t]*- .*\n?)+)',fm,re.M)
        epic=os.path.basename(os.path.dirname(os.path.dirname(path)))
        ticket=scalar(fm,'id')
        # A promoted follow-up moves to a Ready epic and keeps its first address.
        follow_up=epic.startswith('follow-ups') or scalar(fm,'original_address').startswith('gx:follow-ups')
        tickets[epic+'/'+ticket]={'epic':epic,'ticket':ticket,
            'follow_up_body':text[m.end():] if follow_up else None,
            **{k:scalar(fm,k) for k in ('type','status','parent','agent','done_at')},
            'session_ids':re.findall(r'[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}',ids.group(1) if ids else '')}
    return tickets

def read_checks(data):
    """Per (epic, ticket) with a linked record: whether any of its runs failed."""
    failed={}
    try:
        with open(os.path.join(data,'check','gx.jsonl'),errors='replace') as f:
            for line in f:
                try:
                    r=json.loads(line)
                except ValueError:
                    continue
                if r.get('link')=='ticket':
                    key=(r.get('epic'),r.get('ticket'))
                    failed[key]=failed.get(key,False) or r.get('exit')==1
    except FileNotFoundError:
        pass
    return failed

def guidance_name(path):
    path=re.sub(r'^.*/(?:\.claude|\.codex|\.agents)/skills/','skills/',path)
    m=re.search(r'(?:^|/)(skills/.*\.md|\.ai/.*\.md|docs/.*\.md|webui/README\.md|GLOSSARY\.md|CLAUDE\.md|AGENTS\.md)$',path)
    return m.group(1) if m else None

def read_files(tool,arguments):
    """The guidance files a tool call reads."""
    if tool=='Read':
        paths=[str(arguments.get('file_path',''))]
    elif tool=='Bash':
        cmd=str(arguments.get('command',''))
        if not re.search(r'\b(cat|sed|head|tail)\b',cmd) or re.search(r'sed\s+-i|cat\s*>',cmd):
            return []
        paths=re.findall(r'[^\s\'";|&<>]+\.md',cmd)
    else:
        return []
    return [name for name in map(guidance_name,paths) if name]

def parse_transcript(path,responses):
    """One transcript file. Its responses go into `responses`, where the last line of a message id wins."""
    out:dict[str,Any]={'start':None,'models':set(),'skill':None,'first':None,'edit_at':None,'reads':[]}
    pending={}
    with open(path,errors='replace') as f:
        for line in f:
            try:
                o=json.loads(line)
            except ValueError:
                continue
            at=o.get('timestamp')
            out['start']=out['start'] or at
            message=o.get('message') or {}
            content=message.get('content')
            if o.get('type')=='assistant' and message.get('id') and message.get('model')!='<synthetic>':
                responses[message['id']]=(message.get('usage') or {},message.get('model') or '')
                out['models'].add(message.get('model') or '')
                out['first']=out['first'] or message['id']
            blocks:list[Any]=content if isinstance(content,list) else []
            if isinstance(content,str):
                blocks=[{'type':'text','text':content}]
            for index,block in enumerate(blocks):
                if not isinstance(block,dict):
                    continue
                kind=block.get('type')
                if kind=='text' and o.get('type')=='user' and block['text'].startswith(SKILL_PREFIX):
                    head,_,body=block['text'].partition('\n')
                    name=os.path.basename(head.rstrip('/'))
                    if name=='gx-implement':
                        out['skill']=out['skill'] or body.rsplit('\nARGUMENTS:',1)[0].strip()
                    else:
                        key=(o.get('uuid') or (path,at),index)
                        out['reads'].append((key,'skills/%s/SKILL.md'%name,len(block['text']),out['edit_at'] is None))
                elif kind=='tool_use':
                    arguments=block.get('input') or {}
                    if block.get('name') in EDIT_TOOLS:
                        if not SCRATCH.search(str(arguments.get('file_path',''))):
                            out['edit_at']=out['edit_at'] or at
                    else:
                        files=read_files(block.get('name'),arguments)
                        if files:
                            pending[block['id']]=files
                elif kind=='tool_result':
                    files=pending.pop(block.get('tool_use_id'),None)
                    if not files or block.get('is_error'):
                        continue
                    result=block.get('content')
                    size=len(result) if isinstance(result,str) else sum(len(x.get('text','')) for x in result or [] if isinstance(x,dict))
                    for name in files:
                        out['reads'].append(((block.get('tool_use_id'),name),name,size//len(files),out['edit_at'] is None))
    return out

def find_transcripts():
    """Session id to its transcript; the largest wins when several project folders hold one."""
    paths={}
    for path in glob.glob(glob.escape(os.environ['HOME'])+'/.claude/projects/*/*.jsonl'):
        paths.setdefault(os.path.basename(path)[:-len('.jsonl')],[]).append(path)
    return {sid:max(found,key=os.path.getsize) for sid,found in paths.items()}

def add_tokens(tokens,usage,model):
    length='long' if AUTHORING.prompt_of(usage)>AUTHORING.PRICES['long_prompt_over'] else 'short'
    counts=tokens.setdefault(model,{}).setdefault(length,dict.fromkeys(('input','write_5m','write_1h','cache_read','output'),0))
    write1h=(usage.get('cache_creation') or {}).get('ephemeral_1h_input_tokens',0)
    counts['input']+=usage.get('input_tokens',0)
    counts['write_5m']+=usage.get('cache_creation_input_tokens',0)-write1h
    counts['write_1h']+=write1h
    counts['cache_read']+=usage.get('cache_read_input_tokens',0)
    counts['output']+=usage.get('output_tokens',0)

def measure(session_ids,transcripts,skills):
    """A ticket's transcript values. The launched skill texts it saw go into `skills`."""
    sessions=[]
    responses:dict[str,Any]={}
    # Keyed by tool call: a resumed or forked transcript replays earlier lines.
    reads,early={},{}
    for index,sid in enumerate(session_ids):
        session={'id':sid,'start':None,'models':[],'skill':None,'first_call_tokens':None,'subagents':0}
        sessions.append(session)
        path=transcripts.get(sid)
        if not path:
            continue
        main=parse_transcript(path,responses)
        session['start']=main['start']
        session['models']=sorted(main['models'])
        if main['skill']:
            session['skill']=hashlib.sha256(main['skill'].encode()).hexdigest()[:16]
            skills[session['skill']]=main['skill']
        if main['first']:
            session['first_call_tokens']=AUTHORING.prompt_of(responses[main['first']][0])
        subagents=sorted(glob.glob(glob.escape(path[:-len('.jsonl')])+'/subagents/*.jsonl'))
        session['subagents']=len(subagents)
        files=[(main,True)]
        for subagent in subagents:
            parsed=parse_transcript(subagent,responses)
            started_early=main['edit_at'] is None or bool(parsed['start'] and parsed['start']<main['edit_at'])
            files.append((parsed,started_early))
        for parsed,counts_early in files:
            for key,name,size,before_edit in parsed['reads']:
                reads[key]=(name,size)
                # A subagent's own first edit does not end "before the first edit".
                if index==0 and counts_early and (before_edit or parsed is not main):
                    early[key]=(name,size)
    tokens={}
    for usage,model in responses.values():
        add_tokens(tokens,usage,model)
    def per_file(found):
        sizes={}
        for name,size in found.values():
            sizes[name]=sizes.get(name,0)+size
        return sizes
    return {'transcripts_complete':bool(session_ids) and all(sid in transcripts for sid in session_ids),
        'sessions':sessions,'tokens':tokens,'guidance':per_file(reads),'guidance_before_edit':per_file(early)}

# ---- saving

def load_saved(path):
    try:
        with open(path,'rb') as f:
            raw=f.read()
    except FileNotFoundError:
        return {'skills':{},'tickets':{}}
    try:
        saved=json.loads(raw)
        if not (isinstance(saved['skills'],dict) and isinstance(saved['tickets'],dict)
                and all(isinstance(row,dict) for row in saved['tickets'].values())):
            raise ValueError('not the saved rows format')
    except (ValueError,KeyError,TypeError) as error:
        sys.exit('damaged saved file, left as it was: %s: %s'%(path,error))
    return saved

def write_saved(path,saved):
    folder=os.path.dirname(path)
    os.makedirs(folder,exist_ok=True)
    handle,temporary=tempfile.mkstemp(dir=folder,prefix='.'+SAVED_NAME)
    try:
        with os.fdopen(handle,'w') as f:
            json.dump(saved,f,indent=1,sort_keys=True)
            f.write('\n')
        os.chmod(temporary,0o644)
        os.replace(temporary,path)
    finally:
        if os.path.exists(temporary):
            os.remove(temporary)

def can_replace(old,new):
    """Transcripts are deleted with age, so saved values give way only to a reading that saw them all."""
    if not new['transcripts_complete']:
        return False
    had={s['id']:s['subagents'] for s in old['sessions']}
    return all(s['subagents']>=had.get(s['id'],0) for s in new['sessions'])

def update(saved,data,store):
    checks=read_checks(data)
    transcripts=find_transcripts()
    for key,ticket in store.items():
        if ticket['type']!='implement' or ticket['status']!='done' or ticket['done_at']<SINCE:
            continue
        identity=(ticket['epic'],ticket['ticket'])
        row={k:ticket[k] for k in ('epic','ticket','done_at')}
        skills={}
        measured=measure(ticket['session_ids'],transcripts,skills)
        old=saved['tickets'].get(key)
        if old and not can_replace(old,measured):
            measured={k:old[k] for k in measured}
        else:
            saved['skills'].update(skills)
        row.update(measured)
        row['check_recorded']=identity in checks or bool(old and old['check_recorded'])
        row['check_failed']=checks.get(identity,False) or bool(old and old['check_failed'])
        saved['tickets'][key]=row

# ---- the report

def file_at(repo,revision,name):
    shown=subprocess.run(['git','-C',repo,'show','%s:%s'%(revision,name)],capture_output=True,text=True)
    if shown.returncode:
        sys.exit('cannot read %s at %s: %s'%(name,revision,shown.stderr.strip()))
    return shown.stdout

def skill_body(repo,revision):
    return re.sub(r'\A---\n.*?\n---\n','',file_at(repo,revision,SKILL_FILE),flags=re.S).strip()

def first_launches(saved):
    launched={}
    for row in saved['tickets'].values():
        for session in row['sessions']:
            text,start=session['skill'],session['start']
            if text and start:
                launched[text]=min(start,launched.get(text,start))
    return launched

def text_sides(saved,launched,new_body):
    """The side of each launched text that is on one; None when no saved text holds the new body."""
    new=[at for text,at in launched.items() if new_body in saved['skills'][text]]
    if not new:
        return None
    cutoff=min(new)
    return {text:'after' if at>=cutoff else 'before' for text,at in launched.items()
            if at>=cutoff or OLD_FORK_POINT in saved['skills'][text]}

def dollars(row):
    total=0
    for model,lengths in row['tokens'].items():
        for length,n in lengths.items():
            p=AUTHORING.price(model,AUTHORING.PRICES['long_prompt_over']+1 if length=='long' else 0)
            total+=(n['input']*p[0]+n['write_5m']*p[1]+n['write_1h']*p[2]+n['cache_read']*p[3]+n['output']*p[4])/1e6
    return total

def planned_tickets(saved,store,sides):
    """Each side's planned tickets with their forks, and the counts of those left out."""
    children={}
    for key,ticket in store.items():
        if ticket['type']=='implement' and ticket['parent']:
            children.setdefault(ticket['epic']+'/'+ticket['parent'],[]).append(key)
    def descendants(key):
        for child in children.get(key,[]):
            yield child
            yield from descendants(child)
    found={'before':[],'after':[]}
    left={'unfinished':0,'model':0,'neither':0}
    for key,ticket in store.items():
        row=saved['tickets'].get(key)
        if not row or ticket['parent'] or ticket['type']!='implement' or ticket['status']!='done':
            continue
        forks=[k for k in descendants(key) if store[k]['status']!='cancelled']
        models={m for session in row['sessions'] for m in session['models']}
        first:dict[str,Any]=next(iter(row['sessions']),{})
        side=sides.get(first.get('skill',''))
        if any(store[k]['status']!='done' for k in forks):
            left['unfinished']+=1
        elif ticket['agent']=='codex' or models-{MODEL}:
            left['model']+=1
        elif not side:
            left['neither']+=1
        else:
            family=[saved['tickets'].get(k) for k in [key]+forks]
            complete=all(r and r['transcripts_complete'] for r in family)
            recorded=all(r and r['check_recorded'] for r in family)
            found[side].append({'epic':row['epic'],'text':first['skill'],'first_call':first['first_call_tokens'],
                'cost':sum(map(dollars,family)) if complete else None,
                'forked':100*bool(forks),
                'check_failed':100*any(r['check_failed'] for r in family) if recorded else None,
                'opens':{name for r in family for name in r['guidance']} if complete else None,
                'early_tokens':sum(row['guidance_before_edit'].values())/TOKEN_CHARS if complete else None})
    return found,left

def from_review(ticket,store):
    """Whether the ticket's parent chain starts at a code-review ticket."""
    seen=set()
    while ticket['parent'] and ticket['ticket'] not in seen:
        seen.add(ticket['ticket'])
        parent=store.get(ticket['epic']+'/'+ticket['parent'])
        if not parent or parent['type']!='implement':
            return bool(parent) and parent['type']=='code-review'
        ticket=parent
    return False

def review_counts(found,store):
    """Gives each planned ticket its epic's review results per planned ticket; returns the epics left out."""
    epics={t['epic'] for tickets in found.values() for t in tickets}
    mixed={t['epic'] for t in found['before']} & {t['epic'] for t in found['after']}
    bodies=[t['follow_up_body'] for t in store.values() if t['follow_up_body'] is not None]
    ratios,unreviewed={},0
    for epic in epics-mixed:
        own=[t for t in store.values() if t['epic']==epic]
        reviews=[str(t['ticket']) for t in own if t['type']=='code-review' and t['status']=='done']
        if not reviews:
            unreviewed+=1
            continue
        planned=sum(t['type']=='implement' and t['status']=='done' and not t['parent'] for t in own)
        fixes=sum(t['type']=='implement' and t['status']!='cancelled' and from_review(t,store) for t in own)
        address=re.compile(r'gx:%s/(?:%s)(?![0-9a-z])'%(re.escape(epic),'|'.join(map(re.escape,reviews))))
        ratios[epic]=(fixes/planned,sum(bool(address.search(body)) for body in bodies)/planned)
    for tickets in found.values():
        for t in tickets:
            t['review_fixes'],t['review_follow_ups']=ratios.get(t['epic'],(None,None))
    return unreviewed,len(mixed)

def average(values)->float:
    return sum(values)/len(values)

def mean(values):
    """The average of the known values; None when there are none."""
    values=[v for v in values if v is not None]
    return average(values) if values else None

def by_epic(tickets,measure):
    groups={}
    for ticket in tickets:
        if ticket[measure] is not None:
            groups.setdefault(ticket['epic'],[]).append(ticket[measure])
    return [groups[epic] for epic in sorted(groups)]

def interval(before,after):
    """The 95% interval of after minus before, resampling whole epics."""
    rng=random.Random(1)
    def drawn(groups):
        return average([v for _ in groups for v in groups[rng.randrange(len(groups))]])
    differences=sorted(drawn(after)-drawn(before) for _ in range(RESAMPLES))
    # Rounded, so float noise between equal sides is not read as a change.
    return [round(differences[int(RESAMPLES*q)],9) for q in (0.025,0.975)]

def money(value,sign=False):
    if value is None:
        return 'n/a'
    # Rounded first, so that nothing shows as minus zero.
    value=round(value,2)
    return ('-' if value<0 else '+' if sign else '')+'$%.2f'%abs(value)

def share(value,sign=False):
    if value is None:
        return 'n/a'
    return '%+.1f'%value if sign else '%.1f%%'%value

def ratio(value,sign=False):
    if value is None:
        return 'n/a'
    return ('%+.2f' if sign else '%.2f')%(round(value,2)+0.0)

def sign_line(found,measure,label,show,unit,lower_is_news):
    """The sign's report line and its verdict."""
    before,after=(by_epic(found[side],measure) for side in ('before','after'))
    means=[mean([t[measure] for t in found[side]]) for side in ('before','after')]
    difference,spread,low,high=None,'n/a',0,0
    if before and after:
        difference=average(sum(after,[]))-average(sum(before,[]))
        low,high=interval(before,after)
        spread='[%s, %s]%s'%(show(low,sign=True),show(high,sign=True),unit)
    if min(len(before),len(after))<MIN_EPICS:
        verdict='too few epics to judge'
    elif low>0:
        verdict='clearly worse'
    elif not lower_is_news:
        verdict='no large harm seen'
    elif high<0:
        verdict='clearly lower'
    else:
        verdict='no large harm seen; cannot tell if it is lower'
    change=show(difference,sign=True)+(unit if difference is not None else '')
    return '  %s: before %s, after %s, difference %s, 95%% interval %s, epics %d and %d: %s'%(
        label,show(means[0]),show(means[1]),change,spread,len(before),len(after),verdict),verdict

def gate_line(verdicts):
    """One line over all signs, from their (label, verdict) pairs."""
    worse=[label for label,verdict in verdicts if verdict=='clearly worse']
    few=[label for label,verdict in verdicts if verdict=='too few epics to judge']
    if worse:
        return 'Gate: clearly worse: %s. This starts a look at those tickets, not an undo.'%', '.join(worse)
    if len(few)==len(verdicts):
        return 'Gate: too few epics to judge'
    return 'Gate: no large harm seen'+('; too few epics to judge: '+', '.join(few) if few else '')

def missing(found,measure):
    return tuple(sum(t[measure] is None for t in found[side]) for side in ('before','after'))

def guidance_lines(found,saved,file_sizes):
    lines=['','Other guidance files (size at the revision x share of planned tickets, with forks, that open it)']
    for name in OTHER_FILES:
        parts=[]
        for side,sizes in zip(('before','after'),file_sizes):
            opened=mean([name in t['opens'] if t['opens'] is not None else None for t in found[side]])
            parts.append('%s %d characters x %s = %s'%(side,sizes[name],
                share(None if opened is None else 100*opened),
                'n/a' if opened is None else round(sizes[name]*opened)))
        lines.append('  %s: %s'%(name,', '.join(parts)))
    tokens=[mean([t['early_tokens'] for t in found[side]]) for side in ('before','after')]
    lines.append('  guidance tokens read before the first edit (estimate, %s characters per token): before %s, after %s'%(
        TOKEN_CHARS,*('n/a' if n is None else round(n) for n in tokens)))
    lines.append('    left out of these four, missing transcript: before %d, after %d'%missing(found,'opens'))
    return lines

def counted(n,noun):
    return '%d %s%s'%(n,noun,'' if n==1 else 's')

def report(saved,store,new_body,file_sizes):
    launched=first_launches(saved)
    sides=text_sides(saved,launched,new_body)
    if sides is None:
        return ['Cannot compare: no saved skill text holds the body at the new revision.']
    found,left=planned_tickets(saved,store,sides)
    lines=[]
    for side,tickets in found.items():
        texts=sorted({t['text'] for t in tickets},key=launched.__getitem__)
        lines.append('%s: %s, %s'%(side.title(),counted(len(texts),'distinct text'),counted(len(tickets),'planned ticket')))
        for text in texts:
            lines.append('  text %s (%d characters, first launched %s): %s'%(text,len(saved['skills'][text]),
                launched[text][:10],counted(sum(t['text']==text for t in tickets),'ticket')))
        if len(tickets)<SMALL_SIDE:
            lines.append('  Note: the %s side has fewer than %d planned tickets'%(side,SMALL_SIDE))
    lines+=['Left out by model or harness: '+counted(left['model'],'planned ticket'),
        'Not counted yet, with an unfinished fork: '+counted(left['unfinished'],'planned ticket'),
        'On neither side: '+counted(left['neither'],'planned ticket')]
    empty=[side for side,tickets in found.items() if not tickets]
    if empty:
        return lines+['Cannot compare: the %s side has no Sonnet 5.6 planned tickets.'%side for side in empty]
    sizes,calls=[],[]
    for tickets in found.values():
        sizes.append(round(average([len(saved['skills'][t['text']]) for t in tickets])))
        call=mean([t['first_call'] for t in tickets])
        calls.append(None if call is None else round(call))
    lines+=['','Trim (means per planned ticket)',
        '  launched skill size: before %d characters, after %d, difference %+d'%(sizes[0],sizes[1],sizes[1]-sizes[0]),
        '  first-call tokens: before %s, after %s, difference %s'%(calls[0],calls[1],
            'n/a' if None in calls else '%+d'%(calls[1]-calls[0])),
        '','Warning signs (difference is after minus before; intervals resample whole epics)']
    unreviewed,mixed=review_counts(found,store)
    verdicts=[]
    for measure,label,show,unit,lower_is_news,needs in (
            ('cost','cost per planned ticket with its forks',money,'',True,'transcript'),
            ('forked','share that forked',share,' points',True,None),
            ('check_failed','share with a failed gx check',share,' points',False,'check record'),
            ('review_fixes','review fix tickets per planned ticket',ratio,'',False,None),
            ('review_follow_ups','review follow-ups per planned ticket',ratio,'',False,None)):
        line,verdict=sign_line(found,measure,label,show,unit,lower_is_news)
        lines.append(line)
        verdicts.append((label,verdict))
        if needs:
            lines.append('    left out, missing %s: before %d, after %d'%(needs,*missing(found,measure)))
    lines.append('    left out of both, epics with no finished review: %d, with planned tickets on both sides: %d'%(unreviewed,mixed))
    return lines+guidance_lines(found,saved,file_sizes)+['',gate_line(verdicts)]

def main():
    parser=argparse.ArgumentParser(description=__doc__,formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('revisions',nargs='*',help='the old and the new revision; none only saves rows')
    parser.add_argument('--repo',default=os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
        help='the git repo that holds the revisions (default: the repo of this script)')
    args=parser.parse_args()
    if len(args.revisions) not in (0,2):
        parser.error('give both an old and a new revision, or neither')
    # Both are read before anything is saved, so a mistyped revision fails at once.
    bodies=[skill_body(args.repo,revision) for revision in args.revisions]
    file_sizes=[{name:len(file_at(args.repo,revision,name)) for name in OTHER_FILES} for revision in args.revisions]
    data=data_dir()
    path=os.path.join(data,'docs','gx',SAVED_NAME)
    saved=load_saved(path)
    store=read_store(data)
    update(saved,data,store)
    write_saved(path,saved)
    rows=saved['tickets'].values()
    incomplete=sum(not r['transcripts_complete'] for r in rows)
    unchecked=sum(not r['check_recorded'] for r in rows)
    either=sum(not (r['transcripts_complete'] and r['check_recorded']) for r in rows)
    print('saved %d rows, %d with a missing value (%d missing a transcript, %d with no check record): %s'
          %(len(rows),either,incomplete,unchecked,path))
    if bodies:
        print('\n'+'\n'.join(report(saved,store,bodies[1],file_sizes)))

if __name__=='__main__':
    main()
