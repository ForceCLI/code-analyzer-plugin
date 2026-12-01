/**
 * @type String
 * @deprecated hidden by a type without braces
 */
export const hidden = 1;

/**
 * @param {string} x
 * @deprecated
 */
export function noDescription(x) {}

/** @Deprecated title in another case */
export const wrongCase = 1;

/** @deprecated first comment */
/** @deprecated second comment */
export const twoComments = 1;

/** @deprecated before a line comment */
// a line comment
export const lineAfter = 1;

export const /** @deprecated of the declarator */ declaratorDoc = 1, plain = 2;

/** @deprecated - with a dash */
export class Dashed {}

/* Deprecated: a TomDoc block comment. */
export const tomBlock = 1;

/**
 * @returns
 * @deprecated after an empty returns tag
 */
export function emptyReturns() {}

/**
 * @param {Array.<string>} list
 * @deprecated after a type application
 */
export function applied(list) {}

/** @deprecated the default function */
export default function () {}
