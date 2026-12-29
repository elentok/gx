// Vitest reporter of `gx brief vitest -v`: the json reporter drops console
// output, so this one prints it as one marker line.
export default class GxConsoleReporter {
  logs = new Map();

  onUserConsoleLog({ taskId, content }) {
    if (!this.logs.has(taskId)) this.logs.set(taskId, []);
    this.logs.get(taskId).push(...content.replace(/\n$/, '').split('\n'));
  }

  onFinished(files = []) {
    const out = [];
    const take = (id, file, name) => {
      const lines = this.logs.get(id);
      if (!lines) return;
      out.push({ file, name, lines });
      this.logs.delete(id);
    };
    // Names match the json reporter's fullName; output outside any test or
    // suite has no name there.
    const walk = (task, file, titles) => {
      take(task.id, file, titles.join(' '));
      for (const t of task.tasks ?? []) walk(t, file, [...titles, t.name]);
    };
    for (const f of files) {
      take(f.id, f.filepath, '(module)');
      walk(f, f.filepath, []);
    }
    for (const id of this.logs.keys()) take(id, '', 'outside tests');
    if (out.length > 0) process.stdout.write(`\ngx-brief-console:${JSON.stringify(out)}\n`);
  }
}
