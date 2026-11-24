/*
 * fshub bridge: calculator code (CALC_EXEC) and watches (WATCH_SET,
 * WATCH_VALUES). See msfs/bridge/PROTOCOL.md, "Calculator code".
 *
 * No MSFS dependencies: the bridge passes an evaluator that calls
 * execute_calculator_code, and the native tests pass a fake one.
 */
#ifndef FSHUB_CALC_H
#define FSHUB_CALC_H

#include "fshub_proto.h"

#ifdef __cplusplus
extern "C" {
#endif

#define FSHB_CALC_MAX_CODE 1024  /* bytes of RPN, without the NUL */
#define FSHB_CALC_MAX_STRING 255 /* bytes of a string result, without the NUL */
#define FSHB_MAX_WATCHES 1024
#define FSHB_WATCH_PERIOD 0.05f /* seconds between watch evaluations */

/* Evaluates code (NUL-terminated). On success it stores the number result in
 * *num and, when str is not NULL, the string result in str (NUL-terminated,
 * truncated to strsize-1 bytes). Returns false when the code failed. */
typedef bool (*fshb_eval_fn)(void *ctx, const char *code, double *num, char *str, size_t strsize);

typedef struct {
	uint32_t id;
	char *code;
	uint8_t kind; /* FSHB_CALC_NUMBER or FSHB_CALC_STRING */
	double epsilon;
	bool have;     /* cur holds a value */
	bool sent;     /* last holds the value last sent */
	double cur_num, last_num;
	char *cur_str, *last_str; /* FSHB_CALC_MAX_STRING+1 bytes each, string watches only */
} fshb_watch;

typedef struct {
	fshb_eval_fn eval;
	void *ctx;
	fshb_watch *w;
	int n;
	int cap;
	float since;
} fshb_calc;

void fshb_calc_init(fshb_calc *c, fshb_eval_fn eval, void *ctx);
void fshb_calc_free(fshb_calc *c);

/* Runs a CALC_EXEC message (r is positioned after the message header). When
 * the message has a REQUEST_ID it writes the CALC_RESULT reply into out
 * (initialised by the caller) and returns true; otherwise it returns false and
 * leaves out empty. */
bool fshb_calc_exec(fshb_calc *c, fshb_reader *r, fshb_writer *out);

/* Applies a WATCH_SET message. Returns false when a watch was malformed or did
 * not fit; the others are applied. */
bool fshb_calc_watch_set(fshb_calc *c, fshb_reader *r);

/* Removes every watch (WATCH_CLEAR, or a new client session). */
void fshb_calc_watch_clear(fshb_calc *c);

/* Advances the watch timer by dt seconds and evaluates every watch once a
 * period has passed. */
void fshb_calc_tick(fshb_calc *c, float dt);

/* Writes a WATCH_VALUES message with each watch whose value changed since it
 * was last sent (or was never sent) into out (initialised by the caller), and
 * records those values as sent. Returns false, leaving out empty, when nothing
 * changed. */
bool fshb_calc_values(fshb_calc *c, fshb_writer *out);

#ifdef __cplusplus
}
#endif

#endif
