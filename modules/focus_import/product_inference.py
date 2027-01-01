import os
import time
from decimal import localcontext
from queue import Empty, Queue
from threading import Thread

from .cost_assistant import choose_focus, next_check, private_intent, question_topic, summarize
from .product_diagnostics import diagnose


def remaining():
    deadline = os.getenv("HB_PRODUCT_DEADLINE_MS")
    if deadline is None:
        return 12.0
    try:
        return max(0.0, min(12.0, int(deadline) / 1000 - time.time() - 2))
    except (ValueError, OverflowError):
        return 0.0


def product_answer(part, start, end, question, streams):
    answer, signals = summarize(part, start, end)
    intent = private_intent(question)
    answer.update(scenario=None, focus=None, check=None)
    ranking = question_topic(question)
    budget = remaining()
    if not budget:
        return answer, ranking
    stop = time.monotonic() + budget
    results = Queue(maxsize=1)

    def infer():
        with localcontext() as ctx:
            ctx.prec = 100
            if time.monotonic() >= stop:
                return
            focus = choose_focus(intent, signals)
            if not focus or time.monotonic() >= stop:
                results.put((None, None, []))
                return
            check = next_check(focus, signals)
            copies = [row.copy() for row in streams]
            if time.monotonic() < stop:
                diagnose(copies, focus)
            results.put((focus, check, copies))

    try:
        Thread(target=infer, daemon=True).start()
        focus, check, copies = results.get(timeout=max(0, stop - time.monotonic()))
    except (Empty, RuntimeError):
        return answer, ranking
    if time.monotonic() >= stop:
        return answer, ranking
    answer.update(focus=focus, check=check)
    for row, copy in zip(streams, copies):
        if "diagnostic" in copy:
            row["diagnostic"] = copy["diagnostic"]
    return answer, ranking
