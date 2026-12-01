import type { SurveyQuestion, SurveyType } from './api/client.js';

export const surveyTypes: { type: SurveyType; label: string }[] = [
	{ type: 'text', label: 'Text' },
	{ type: 'textarea', label: 'Text (multiple lines)' },
	{ type: 'integer', label: 'Integer' },
	{ type: 'float', label: 'Number' },
	{ type: 'choice', label: 'Choice' },
	{ type: 'multichoice', label: 'Multiple choice' }
];

export const isChoice = (type: SurveyType) => type === 'choice' || type === 'multichoice';
export const isNumber = (type: SurveyType) => type === 'integer' || type === 'float';

/** A survey question as the template form edits it. */
export type SurveyDraft = {
	variable: string;
	label: string;
	description: string;
	type: SurveyType;
	required: boolean;
	min: number | null;
	max: number | null;
	/** The default of a text, number or choice question ('' or null for none). */
	default: string | number | null;
	/** The defaults of a multichoice question. */
	defaults: string[];
	/** The choices, one per line. */
	choices: string;
};

export function newDraft(): SurveyDraft {
	return {
		variable: '',
		label: '',
		description: '',
		type: 'text',
		required: false,
		min: null,
		max: null,
		default: '',
		defaults: [],
		choices: ''
	};
}

export function toDraft(q: SurveyQuestion): SurveyDraft {
	const d = q.default;
	return {
		variable: q.variable,
		label: q.label,
		description: q.description ?? '',
		type: q.type,
		required: q.required,
		min: q.min ?? null,
		max: q.max ?? null,
		default: typeof d === 'string' || typeof d === 'number' ? d : '',
		defaults: Array.isArray(d) ? d.filter((x): x is string => typeof x === 'string') : [],
		choices: (q.choices ?? []).join('\n')
	};
}

export function draftChoices(d: SurveyDraft): string[] {
	return d.choices
		.split('\n')
		.map((c) => c.trim())
		.filter(Boolean);
}

/** The question for d, with only the fields its type has. */
export function fromDraft(d: SurveyDraft): SurveyQuestion {
	const q: SurveyQuestion = {
		variable: d.variable.trim(),
		label: d.label.trim() || d.variable.trim(),
		type: d.type,
		required: d.required
	};
	if (d.description.trim()) q.description = d.description.trim();
	if (isChoice(d.type)) {
		const choices = draftChoices(d);
		q.choices = choices;
		if (d.type === 'multichoice') {
			const defaults = d.defaults.filter((x) => choices.includes(x));
			if (defaults.length) q.default = defaults;
		} else if (typeof d.default === 'string' && choices.includes(d.default)) {
			q.default = d.default;
		}
		return q;
	}
	if (d.min !== null) q.min = d.min;
	if (d.max !== null) q.max = d.max;
	if (
		isNumber(d.type) ? typeof d.default === 'number' : typeof d.default === 'string' && d.default
	) {
		q.default = d.default;
	}
	return q;
}

/** A launcher's answer to a question, as its field holds it. */
export type SurveyAnswer = string | number | null | string[];

/** The answer a question's field starts with: its default, else the template's value, else blank. */
export function initialAnswer(q: SurveyQuestion, current: unknown): SurveyAnswer {
	for (const v of [q.default, current]) {
		if (
			q.type === 'multichoice'
				? Array.isArray(v)
				: isNumber(q.type)
					? typeof v === 'number'
					: typeof v === 'string'
		) {
			return v as SurveyAnswer;
		}
	}
	return q.type === 'multichoice' ? [] : isNumber(q.type) ? null : '';
}

/**
 * The extra vars a launcher's answers set. Blank answers are left out, so
 * the question's default (or the template's value) applies.
 */
export function surveyVars(qs: SurveyQuestion[], answers: SurveyAnswer[]): Record<string, unknown> {
	const vars: Record<string, unknown> = {};
	qs.forEach((q, i) => {
		const a = answers[i];
		if (a === null || a === '' || (Array.isArray(a) && a.length === 0)) return;
		vars[q.variable] = a;
	});
	return vars;
}
