<script lang="ts">
	import {
		draftChoices,
		isChoice,
		isNumber,
		newDraft,
		surveyTypes,
		type SurveyDraft
	} from '#lib/survey.js';

	/**
	 * Edits a job template's survey: questions launchers answer, each
	 * setting one extra variable. Launchers may answer them even if the
	 * template doesn't prompt for extra variables.
	 */
	let { questions = $bindable([]) }: { questions: SurveyDraft[] } = $props();

	function move(i: number, by: number) {
		const q = questions.splice(i, 1)[0];
		questions.splice(i + by, 0, q);
	}

	const sizeLabel = (d: SurveyDraft) => (isNumber(d.type) ? 'value' : 'length');
</script>

<div class="survey">
	{#each questions as q, i (q)}
		<fieldset>
			<legend>
				{q.label || q.variable || `Question ${i + 1}`}
				<span class="row-actions">
					<button
						type="button"
						class="secondary small"
						disabled={i === 0}
						onclick={() => move(i, -1)}>Up</button
					>
					<button
						type="button"
						class="secondary small"
						disabled={i === questions.length - 1}
						onclick={() => move(i, 1)}>Down</button
					>
					<button type="button" class="danger small" onclick={() => questions.splice(i, 1)}
						>Remove</button
					>
				</span>
			</legend>
			<div class="form-grid">
				<label>
					Variable
					<input
						bind:value={q.variable}
						required
						maxlength="128"
						pattern="[A-Za-z_][A-Za-z0-9_]*"
						title="Letters, digits and _, not starting with a digit"
						class="code"
						placeholder="app_version"
					/>
				</label>
				<label>
					Question
					<input bind:value={q.label} maxlength="256" placeholder="Which version to deploy?" />
				</label>
				<label>
					Type
					<select bind:value={q.type}>
						{#each surveyTypes as st (st.type)}
							<option value={st.type}>{st.label}</option>
						{/each}
					</select>
				</label>
				<label>
					Description <span class="muted small">optional</span>
					<input bind:value={q.description} maxlength="1024" />
				</label>
			</div>
			{#if isChoice(q.type)}
				<div class="form-grid">
					<label>
						Choices <span class="muted small">one per line</span>
						<textarea
							bind:value={q.choices}
							required
							rows={Math.min(8, Math.max(3, q.choices.split('\n').length + 1))}></textarea>
					</label>
					<label>
						Default
						{#if q.type === 'multichoice'}
							<select multiple bind:value={q.defaults}>
								{#each draftChoices(q) as c (c)}
									<option value={c}>{c}</option>
								{/each}
							</select>
						{:else}
							<select bind:value={q.default}>
								<option value="">None</option>
								{#each draftChoices(q) as c (c)}
									<option value={c}>{c}</option>
								{/each}
							</select>
						{/if}
					</label>
				</div>
			{:else}
				<div class="form-grid">
					<label>
						Minimum {sizeLabel(q)}
						<input
							type="number"
							bind:value={q.min}
							min={isNumber(q.type) ? undefined : 0}
							step="any"
						/>
					</label>
					<label>
						Maximum {sizeLabel(q)}
						<input
							type="number"
							bind:value={q.max}
							min={isNumber(q.type) ? undefined : 0}
							step="any"
						/>
					</label>
					<label>
						Default <span class="muted small">optional</span>
						{#if isNumber(q.type)}
							<input
								type="number"
								bind:value={q.default}
								step={q.type === 'integer' ? 1 : 'any'}
								min={q.min ?? undefined}
								max={q.max ?? undefined}
							/>
						{:else}
							<input bind:value={q.default} maxlength={q.max ?? undefined} />
						{/if}
					</label>
				</div>
			{/if}
			<label class="inline">
				<input type="checkbox" bind:checked={q.required} />
				Required <span class="muted small">launchers must answer it, unless it has a default</span>
			</label>
		</fieldset>
	{/each}

	<button type="button" class="secondary" onclick={() => questions.push(newDraft())}>
		Add question
	</button>
</div>

<style>
	.survey {
		margin-bottom: 0.75rem;
	}

	fieldset {
		border: 1px solid var(--border);
		border-radius: var(--radius);
		margin: 0 0 0.75rem;
		padding: 0.5rem 0.75rem 0.75rem;
	}

	legend {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		font-weight: 500;
		padding: 0 0.25rem;
	}

	label.inline {
		display: flex;
		align-items: baseline;
		gap: 0.4rem;
		font-weight: normal;
	}
</style>
