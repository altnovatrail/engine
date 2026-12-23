# RUN.md — work plan of engine

What engine does, does not do and how it is built — [docs/architecture.md](docs/architecture.md); why — [docs/decisions.md](docs/decisions.md). The platform is in `spec/`, a submodule at tag v0.28.0: the component's card — architecture 3.8 spec; the order of repositories — repositories 6 spec; learners' data and law — privacy spec; the platform's decisions — spec's log. Small tasks, one at a time, each reviewed by the author; only the current epic is in detail (R19 spec). Other tables, each a file opening with its rules (R153 spec): 2, epics for later — [run/EPICS.md](run/EPICS.md); 3, questions to the author — [run/QUESTIONS.md](run/QUESTIONS.md); 4, debt — [run/DEBT.md](run/DEBT.md). Open tasks outside an epic — their bodies in [run/TASKS.md](run/TASKS.md) (R155 spec), their rows in table 1 (rule 9; R27).

Language (R154 spec): rules and tables in English, terse, for the session; the epic's description, table 1 and the bodies of tasks — in table 1's epic and in `run/TASKS.md` — in Russian: the author writes and reviews them.

## Rules

A task starts with «Выполни задачу T01 из RUN.md» in a new session in the devcontainer. One task — one session (R143 spec): the hook `UserPromptSubmit` of [.claude/settings.json](.claude/settings.json) — `spec/tools/session/` — stops «Выполни задачу T…» or «планируй T…» of another task in the same session and names `/clear`; the same task passes.

1. Do only the named task; touch other tasks' files only where it requires.
2. Read first: [CLAUDE.md](CLAUDE.md) with the rules it imports (RULES.md of `spec/`), the task — in table 1, or only its own body of `run/TASKS.md` (its opening says how) —, the sections it cites — its own and spec's —, [docs/decisions.md](docs/decisions.md).
   - Conflict with the documents or something missing — stop and ask; never guess.
   - A gap in the component itself — a subsection of [docs/architecture.md](docs/architecture.md), section 2. A gap across repositories — a row of [run/QUESTIONS.md](run/QUESTIONS.md) whose question opens with the mark «For spec's registers»: spec's session finds it on `main`, and it gets its О-, П- or Т- number once the author decides it there (R81 spec; RULES.md, Across repositories).
   - From `run/DEBT.md` and `run/QUESTIONS.md` take only the rows the task and its sections name and those `grep -n` finds by the paths and parts it changes (R143 spec).
   - The checks of a part the task touches — its rule in `.claude/rules/` (CLAUDE.md, Environment).
3. **Devcontainer only.** If `NOVATRAIL_DEVCONTAINER` is not `1`, stop before the first edit and ask to reopen in the container; "only documents" is no reason to go on. If `spec/` is empty, ask for `git submodule update --init`. Exception: a cloud session the author started for the task runs the checks it can reach, and its report names each one that did not run.
4. Outside this repository — editing `spec` or other repositories, their settings, anything that costs money — only after a warning (what, where, cost) and the author's confirmation. `spec/` is read only here; a task of its own moves it to a new tag.
   - Exception, no confirmation: the task's checks by R146 spec — browser: Playwright in the devcontainer, custom-token sign-in of a stand-in user on the dev project; AI: the `tutor` stub in `api` dev mode. A real AI call only where the task checks the model's words: dev key under the author's spend limit at the provider, within the task's ceiling, or with confirmation where it has none; «Сделано» names the provider, the calls and the cost.
   - Nothing on devices: engines are Chromium, WebKit and Firefox in CI; what only a device shows — pen, device voices, VoiceOver and TalkBack, the home screen — stays a row of [run/DEBT.md](run/DEBT.md) until the author decides otherwise.
5. A fact no run checks — a law, terms, a price, a page with no version — from the primary source, with quote and date read, as a record of [docs/sources.md](docs/sources.md), kept by its opening; documentation or code at a version or commit — a link beside the claim; NovaTrail's and MathTrail's files — git at a commit. What is not confirmed is not stated: it becomes an open question.
6. End with the checks of what the task changed. Documents: `just -f spec/justfile docs-check-repo` (R32 spec) — relative links lead to existing files and headings; the rule of citations of `spec/RULES.md` holds; each О-, П-, Т-, each record of spec cited — `sources 2.3 spec`, `measurements 1.4 spec` — and each spec section and number the plan cites — «architecture 3.5 spec», «R18 spec» — exists in `spec/` at its tag, and own records and sections exist, but for records cited in the archives `docs/plan/`, which keep citing a removed one; R numbers in the headings of the log do not repeat and the log's opening names the next free one, above each; numbers В in [run/QUESTIONS.md](run/QUESTIONS.md) and Д in [run/DEBT.md](run/DEBT.md) do not repeat and the next free one is above each. If the tag of `spec` is older than this check, check the same by hand.

   Then `/code-review high`, one round: fix the findings, do not rerun. A small change may skip the review even if «Как проверить» names it.
7. Do not commit: the author commits after review. The exceptions are the author's word «доведи до мержа» and a run of spec's orchestrator, «Сделай эпик E…»: its executor works by the contract `spec/tools/orchestrator/executor.md` — commits, pushes and opens the pull request, never merges; the orchestrator merges on green checks (R156 spec; R26).
8. End with a short report in Russian: what was done, files, how to check, what the review found or why there was none, what is open and the rows «For spec's registers».
9. When done: table 1 `[ ]` → `[x]`; append to the body «Сделано (дата)» — one line, what was done and its pull request, which says how it was checked; where the author commits after review, the report says it. What stays open is rows, not text: a question for the author, of [run/QUESTIONS.md](run/QUESTIONS.md); what is put off, of [run/DEBT.md](run/DEBT.md) (R160 spec).
   - Then move the body verbatim, relative links fixed, to the epic archive `docs/plan/<epic>.md`, with a gist sentence — an unheaded list item at the start of the receiving section: «T01 — сделана <дата>: <итог одной фразой>». Neither stays here, and a search by heading finds one body, in the archive (R153 spec).
   - A task outside an epic is a row of table 1 marked «— вне эпика», as T48 was, with or without a current epic, and its body is in `run/TASKS.md` (R27). Done, its body leaves `run/TASKS.md` for the current epic's archive, section «Задачи вне эпика, сделанные за его время»; with no current epic, for the last done epic's archive, section «Задачи вне эпика, сделанные после него» (R19 spec and its 2026-11-13 amendment). Its row stays in table 1: it goes to the archive with the epic's table, or, with no epic, leaves when the next one is laid out.
10. Language (RULES.md spec, Hard rules; R154 spec): this plan and `run/` in English, the bodies of tasks, the epic archives `docs/plan/` and the reports in Russian; `docs/` in English; README, CLAUDE.md, AGENTS.md, code, comments, schema descriptions, prompts and normative texts for authors in English; commit messages and a pull request's title and description in English and terse, for the session, never a copy of the report.
11. A task larger than one review (≈ 30–60 minutes of reading): propose a split before starting.
12. Before a new task, close the findings on the previous one, once SonarCloud, CodeQL and Scorecard run here (R30 spec); an allowed departure from rule 1. SonarCloud sees merged code: its verdict on the previous task is in [New Code](https://sonarcloud.io/summary/new_code?id=altnovatrail_engine); CodeQL and Scorecard — the Security tab, `gh api 'repos/altnovatrail/engine/code-scanning/alerts?state=open'`. Fix in code first; "false positive" is the last resort, with the reason in words; what a change cannot close stays open — shared reasons in R33 spec, own ones in the log, like R51 canvas-api. Never skip silently. Report these fixes in a separate paragraph: the author commits them apart from the task.

**Statuses:** `[ ]` not started; `[x]` done, the executor marks it; `[-]` not done — the author's decision, reason in the task; `[?]` deferred — the author's decision, reason and when to return in the task. A task that fails the author's review returns to `[ ]` with what to fix.

**Who:** «Claude» — the executor does it, the author reviews; «Claude, проверяю я» — texts the author reads line by line; «я + Claude» — the author does some steps: decisions, sign-ins, GitHub settings, confirmations by rule 4.

**Plan:** «да» — plan mode first: decisions missing from the documents, or larger than one review (rule 11); «—» — run at once.

**Task body** (Russian): «Цель», «Сделать», «Как проверить», «Разделы»; as needed «Не делать», «Решить при планировании», «Мой шаг», «Стоимость», «Риски»; from planning «Почему», «Решено автором (дата)», «Выяснилось при планировании»; when done «Сделано (дата)» (rule 9).

**Citations** — RULES.md spec, Citations: a task's number and a dated line stand only here, in `run/` and in `docs/plan/` (R171 spec); outside them a text cites no decision and no section, and only a fact no run checks, or a measurement, cites its record — `sources 1.1` or `measurements 1.1`, spec's `sources 2.3 spec`. spec's open questions — «Т-22», «П-7», «О-2» — stand anywhere: the repository keeps no registers. In the plan, own sections — `architecture 2`, own decisions — `R03`; spec's sections and decisions — «architecture 3.5 spec», «R18 spec»; other NovaTrail repositories' decisions — «R03 api»; MathTrail's — «R44 canvas-api», «R163 standalone», in a list «canvas-api: R44, R59». Each log numbers its own: «R19 spec» and `R19` of this log differ. A task — «T03», from another repository «T03 engine»; one not here is in `run/TASKS.md` or an archive: `grep -n '^#### T03\.' RUN.md run/TASKS.md docs/plan/*.md`. Task numbers are global and never reused: take the one free when writing it down.

## Epics

- **Table 1** is the current epic: its tasks in detail, run one at a time, and the rows of the tasks outside an epic (rule 9).
- **Next epic.** Once table 1 is all checked, the author picks the next epic from [run/EPICS.md](run/EPICS.md) and splits it with Claude in plan mode into tasks of one review each, into table 1 and this file. The planning runs `just -f spec/justfile docs-check-repo --room` once: it prints what stands within a fifth of its budget of size, and what the epic would push over it gets a task.
- **A done epic** goes to `docs/plan/<epic>.md` (R59 canvas-api): bodies and gist sentences are there already (rule 9); move its description and table of tasks verbatim; questions and debt stay in `run/`; until the next epic, table 1 reads «Current epic — none» and names it as the last done epic; measure the epic's sessions — `just -f spec/justfile tokens-report --since <first day of the epic> --row` — as a row of the table of measurements of [docs/measurements.md](docs/measurements.md), section 4; a new analysis by the threshold of R145 spec. Never read an archive whole: take the task cited. What the openings of the tables and the list of done epics held until 2026-11-16 is in [docs/plan/E5.md](docs/plan/E5.md), section «Начала таблиц 1–4 и «Сделанные эпики» RUN.md».

## Table 1. Current epic — none

Последний сделанный эпик — E5, архив [docs/plan/E5.md](docs/plan/E5.md). Следующий я выбираю, когда для него придёт причина, и разворачиваю здесь вместе с Claude в режиме планирования ([run/EPICS.md](run/EPICS.md)); до тех пор в таблице — задачи вне эпика (правило 9).

| Статус | ID | Задача | Кто | План | Зависит от |
|---|---|---|---|---|---|
| [x] | T62 | Переход на `spec` v0.17.12 — вне эпика | Claude | — | T60; мерж ветки `e5-corridor-round-2` |
| [x] | T63 | План по R153–R155 spec: таблицы в `run/`, план на английском — вне эпика | Claude | — | T62 |
| [x] | T64 | Переход CI на релиз `.github` `v0.1.24` — вне эпика | Claude | — | T63 |
| [x] | T65 | Скорость CI: строка 7.20 — вне эпика | Claude | — | — |
| [x] | T66 | Гейт частями на теге `sim` строки 7.19 — вне эпика | Claude | — | тег `sim` строки 7.19 COORDINATION.md spec |
| [x] | T67 | Переход CI на релиз `.github` строки 7.13 — вне эпика | Claude | — | релиз `.github` строки 7.13 COORDINATION.md spec |
| [x] | T68 | Переход на тег `spec` строки 7.14 со стадией `toolchain-core` — вне эпика | Claude | — | T66, T67; тег `spec` строки 7.14 COORDINATION.md spec |
| [x] | T69 | README без «Status», «License», фразы о языках и версии spec — вне эпика | Claude | — | — |
| [x] | T70 | Переход на тег `spec` v0.18.14 — вне эпика | Claude | — | T69 |
| [x] | T71 | README — только описание компонента и его место в архитектуре — вне эпика | Claude | — | T70 |
| [x] | T72 | Переход на тег `spec` v0.18.27 — вне эпика | Claude | — | T71 |
| [x] | T73 | Тексты без истории (R160 spec) и тег `spec` v0.18.34 — вне эпика | Claude | — | T72 |
| [x] | T74 | Без истории: CLAUDE.md, README, `docs/README.md`, раздел 1 архитектуры — вне эпика | Claude | — | T73 |
| [x] | T75 | Без истории: раздел 2 архитектуры — вне эпика | Claude | — | T74 |
| [x] | T76 | Без истории: раздел 3 архитектуры — вне эпика | Claude | — | T75 |
| [x] | T77 | Комментарии кода по R160 spec — вне эпика | Claude | — | T73 |
| [x] | T78 | Переход на тег `spec` v0.19.4 — вне эпика | Claude | — | — |
| [x] | T79 | Переход на тег `spec` v0.19.11 — вне эпика | Claude | — | — |
| [x] | T80 | Ссылки по R171 spec: план, CLAUDE.md, `.claude/rules/`, комментарии кода; разбивка — вне эпика | Claude | да | T79 |
| [x] | T81 | Ссылки по R171 spec: журнал, раздел «The choice rule» — вне эпика | Claude | — | T80 |
| [x] | T82 | Ссылки по R171 spec: журнал, разделы о теге `spec`, кодах, типах и сборке для устройства — вне эпика | Claude | — | T80 |
| [x] | T83 | Ссылки по R171 spec: журнал, от «The frame and CI» до «The speed of the choice» — вне эпика | Claude | — | T80 |
| [x] | T84 | Ссылки по R171 spec: журнал, от «The tag `spec` v0.15.0» до конца и его начало — вне эпика | Claude | — | T80 |
| [x] | T85 | Ссылки по R171 spec: архитектура, разделы 1 и 2 — вне эпика | Claude | — | T80 |
| [x] | T86 | Ссылки по R171 spec: архитектура, разделы 3 и 4 — вне эпика | Claude | — | T80 |
| [x] | T87 | Ссылки по R171 spec: источники, замеры и ключ проверки — вне эпика | Claude | — | T81–T86 |
| [x] | T88 | Переход на тег `spec` v0.19.12 — вне эпика | Claude | — | — |
| [x] | T89 | Ссылки по строгому правилу R171 spec: проход по первой части — вне эпика | Claude | — | T88 |
| [x] | T90 | Переход на тег `spec` v0.19.17 — вне эпика | Claude | — | — |
| [x] | T91 | Переход на тег `spec` v0.19.20; `sources` по правилу записей: вводная, ссылки на записи `spec`, темы `.github` и Go — вне эпика | Claude | да | — |
| [x] | T92 | `sources` по правилу записей: темы standalone, исследований, `modules`, `api` и `learner-model` — вне эпика | Claude | — | T91 |
| [x] | T93 | `sources` по правилу записей: тема `sim` — вне эпика | Claude | — | T92 |
