#include "textflag.h"

// The doubles have registers of their own: what comes after them is the
// second argument
TEXT uiaFromPoint<>(SB), NOSPLIT|NOFRAME, $0
	MOVD  R1, R3
	FMOVD F0, R1
	FMOVD F1, R2
	MOVD  ·uiaFromPointCB(SB), R16
	JMP   (R16)

TEXT uiaSetRange<>(SB), NOSPLIT|NOFRAME, $0
	FMOVD F0, R1
	MOVD  ·uiaSetRangeCB(SB), R16
	JMP   (R16)

TEXT ·uiaFromPointAddr(SB), NOSPLIT, $0-8
	MOVD $uiaFromPoint<>(SB), R0
	MOVD R0, ret+0(FP)
	RET

TEXT ·uiaSetRangeAddr(SB), NOSPLIT, $0-8
	MOVD $uiaSetRange<>(SB), R0
	MOVD R0, ret+0(FP)
	RET
