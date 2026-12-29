"use client";

import { useRef } from "react";
import { Enter } from "@/components/motion/Enter";
import { Container } from "@/components/ui/Section";
import { order } from "@/lib/order";
import styles from "./Story.module.css";
import { StoryFigure } from "./StoryFigures";
import { StoryStage } from "./StoryStage";
import { steps } from "./steps";
import { useStory } from "./useStory";

const state = (i: number, step: number) => (i === step ? "on" : i < step ? "past" : "next");

export function Story() {
  const root = useRef<HTMLElement>(null);
  const { step, goTo } = useStory(root);

  return (
    <section ref={root} id="how-it-works" className={styles.story} data-ground="mist" aria-labelledby="story-title">
      <Container>
        <Enter className={styles.intro}>
          <h2 id="story-title" data-move="write">One day, seven lines, and one that nobody booked.</h2>
          <p data-move="write" style={order(1, 160)}>
            Follow a provider statement from the file to the signed close. The day is illustrative. The score, the
            signals and the finding are what the engine returns for these lines.
          </p>
        </Enter>
      </Container>

      <div className={styles.track} data-track>
        <div className={styles.frame}>
          <div className={styles.text}>
            <ol className={styles.steps}>
              {steps.map((s, i) => (
                <li key={s.name} className={styles.step} data-step data-state={state(i, step)}>
                  <div className={styles.words}>
                    <p className={styles.stepName}>
                      <span className="num">{i + 1}</span> {s.name}
                    </p>
                    <h3>{s.title}</h3>
                    <p>{s.body}</p>
                  </div>
                  <div className={styles.inline}>
                    <StoryFigure index={i} />
                  </div>
                </li>
              ))}
            </ol>
            <div className={styles.rail} role="group" aria-label="Go to step">
              {steps.map((s, i) => (
                <button
                  key={s.name}
                  type="button"
                  data-state={state(i, step)}
                  aria-current={i === step ? "step" : undefined}
                  onClick={() => goTo(i)}
                >
                  {s.name}
                </button>
              ))}
            </div>
          </div>
          <div className={styles.stageWrap}>
            <StoryStage />
          </div>
        </div>
      </div>
    </section>
  );
}
