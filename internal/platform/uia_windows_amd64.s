#include "textflag.h"

// The doubles of the second and the third argument go to the registers the
// integers have there
TEXT uiaFromPoint<>(SB), NOSPLIT|NOFRAME, $0
	MOVQ X1, DX
	MOVQ X2, R8
	MOVQ ·uiaFromPointCB(SB), AX
	JMP  AX

TEXT uiaSetRange<>(SB), NOSPLIT|NOFRAME, $0
	MOVQ X1, DX
	MOVQ ·uiaSetRangeCB(SB), AX
	JMP  AX

TEXT ·uiaFromPointAddr(SB), NOSPLIT, $0-8
	LEAQ uiaFromPoint<>(SB), AX
	MOVQ AX, ret+0(FP)
	RET

TEXT ·uiaSetRangeAddr(SB), NOSPLIT, $0-8
	LEAQ uiaSetRange<>(SB), AX
	MOVQ AX, ret+0(FP)
	RET
