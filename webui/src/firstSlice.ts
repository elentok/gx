/** The first Slice of an epic or Initiative page, if it has one. */
export const firstSlice = <S>(of: { slices?: S[] | null }): S | undefined => of.slices?.[0]
