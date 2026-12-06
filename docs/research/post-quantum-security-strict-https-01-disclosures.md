# December 2026 post-quantum disclosures: what they prove

Ticket: `gx:post-quantum-security-strict-https/01`. Tests Assumption A2 of the Initiative `gx:post-quantum-security`.
Read on 2026-12-06. Repo commit for the code facts: `dafc30efc`.

## Answer in short

- A2 holds: no source shows a practical break of ML-KEM or ML-DSA.
- The one real result is a quantum algorithm against structured lattices (Module-LWE and the like). It is asymptotic, "galactic", and costs about 2^1000 quantum operations or more at ML-KEM-512 and ML-DSA-44 sizes (CIRG, IBM, Cloudflare).
- It lowers long-term confidence in structured lattices. CIRG expects the attack to be improved. That is a reason for hybrids and agility, not a reason to reorder the rollout.
- Every government and industry statement rests on that evidence or on nothing public. The US statement names no algorithm and gives no evidence.
- The RSA, ECC and "AI lab broke encryption" rumours have no public evidence (no paper, code or factors).
- Hybrid X25519MLKEM768 still protects recorded traffic if one half is broken, as long as the other half holds. It does not help if both break.
- Rollout order stands. The held questions get one input from this work: strict mode should accept hybrid groups only, never a pure ML-KEM group.

## 1. Claims and their evidence

Legend: PUBLIC = a paper, code, or a reproduced result is public. STATEMENT = rests on an assertion only.

| # | Claim | Source and date | Evidence |
|---|---|---|---|
| 1 | Anthropic published four lattice papers found by an internal Claude model. | Anthropic formal-math repo README; CIRG 2026-11-30; NCSC 2026-12-01 | PUBLIC. Four PDFs and a Lean 4 formalization: 132 main and 190 further statements, checked with the Comparator tool and the nanoda kernel. I did not build or replay it. The README says the formalization was written by AI and that the reader must judge whether the statements match the papers. |
| 2 | Paper 1: a quantum quasi-polynomial-time algorithm for some Module-LWE and module-lattice problems. Cost n^poly(k) log n for rank k, power-of-two cyclotomic degree n. | CIRG 2026-11-30; repo README | PUBLIC (paper and Lean statement `ModuleLWETheorem`). Cost at fixed rank is n^O(log n). |
| 3 | The attack is galactic. It needs far more computation than the best earlier attacks, and large-scale quantum hardware. | CIRG 2026-11-30; IBM 2026-12-01; Cloudflare "PQ is still safe" | PUBLIC for the asymptotics. The cost figure (2^1000 quantum operations is below the cost for ML-KEM-512 and ML-DSA-44) comes from Anthropic's report and CIRG, as quoted by IBM and Cloudflare. CIRG says AI models helped estimate it, under attacker-favourable assumptions. I could not fetch Anthropic's own report, so I did not check the figure there. |
| 4 | ML-KEM and ML-DSA raise security by rank k with n fixed at 256, so the asymptotic speedup in n does not apply directly. | CIRG footnote 3; IBM | PUBLIC reasoning. IBM adds that the attack cost still grows exponentially in rank. |
| 5 | No improvement in classical attacks on mainstream lattice systems. No improvement in quantum attacks on unstructured lattices (for example FrodoKEM). | CIRG; IBM | STATEMENT from Anthropic's report, endorsed by CIRG members. Unstructured-lattice papers 2 to 4 are PUBLIC and formalized. |
| 6 | The attack will probably be improved. Whether improvements reach NIST parameters is the open question. | CIRG; IBM | STATEMENT (expert opinion). |
| 7 | Anthropic's confidence in structured lattices fell, and rose in unstructured ones. | Press summaries only (fourweekmba and others) | Secondary. I did not find the primary text. Treat as unconfirmed wording. |
| 8 | A July 2026 attack on HAWK (an undeployed lattice signature candidate) found with Claude's help. HAWK was withdrawn from standardisation. | Leiden University news, August 2026 (via search result); hackernoon timeline | Partly PUBLIC (ePrint 2026/1298 and 2026/1318 discuss HAWK). Not a NIST standard, so it does not touch ML-DSA. I did not fetch the ePrint papers or the Anthropic report. |
| 9 | Joint industry statement (2026-12-02): Amazon, Anthropic, Apple, Cloudflare, Google, Meta, Microsoft, OpenAI and Oracle back CISA guidance to adopt NIST PQC and speed up migration. | anthropic.com | STATEMENT. The page cites no paper and names no algorithm. |
| 10 | US statement (2026-12-02, ONCD, NSA and CISA): recent SI advances "do not present an immediate and widespread threat" to the affected cryptography. | CISA page; White House PDF (text extracted with pdftotext) | STATEMENT. Basis is "in consultation with these technology companies". It calls this a current assessment. |
| 11 | Cloudflare (2026-12-03): fully post-quantum moves from 2029 to 2027. Encryption first, authentication second. 73% of human traffic already post-quantum encrypted. | blog.cloudflare.com/project-quantum-leap | Mixed. The 73% figure links to Cloudflare Radar (public data). The reason for acceleration is a "risk analysis" with no named break. The post names no algorithm, no ML-KEM and no paper. |
| 12 | Cloudflare (2026-12-03 update to "PQ is still safe"): the results do not indicate a fundamental flaw in ML-KEM or ML-DSA. A straightforward implementation needs billions of logical qubits. Quantum computers more likely break RSA and ECC before lattices. | blog.cloudflare.com/pq-is-still-safe | STATEMENT with arithmetic from the papers. |
| 13 | CIRG (2026-11-30), 21 cryptographers acting personally: continue the transition, use hybrids from different foundations, pick the highest security level, design for agility, standardize more diverse schemes. | cirg.org/statements/1 | STATEMENT (expert assessment). CIRG says Anthropic shared results with several members on 2026-11-16. It is independent of Anthropic (per the hackernoon timeline of a Weis post; unverified by me). |
| 14 | NCSC (2026-12-01, modified 2026-12-03): the research does not threaten ML-KEM and ML-DSA. A practical attack needs "enormous" resources. Stay on schedule, focus on 2031. | ncsc.gov.uk | STATEMENT. It gives no figures and cites the Anthropic papers only. |
| 15 | IBM Research (2026-12-01, by a CIRG member): no practical threat. RSA and ECC face quantum attacks that need far fewer resources, so do not delay. | research.ibm.com | STATEMENT, same evidence as CIRG. |

## 2. What the US government left undisclosed

From the statement text (CISA page and PDF, 2026-12-02):

- No company is named (only "American SI companies").
- No discovery, weakness, affected system or mathematical result is described.
- No algorithm is named, neither affected nor recommended.
- No dates or deadlines. "Expeditiously" is the only timing word.
- No technical guidance, mitigation or migration schedule.
- The basis for "no immediate and widespread threat" is only "in consultation with these technology companies".
- It does not link to Executive Order 14412 ("Securing the Nation Against Advanced Cryptographic Attacks", June 2026) or to the companies' disclosures.
- The word "some cryptography currently in use" leaves open which cryptography. It does not say whether that covers RSA, ECC or lattices.
- The wording is "immediate and widespread". It does not rule out a limited or later threat.

## 3. Rumours of practical breaks

Sources: MIT Technology Review explainer (2026-11-30) and a hackernoon timeline (as of 2026-11-29). Both are secondary. I did not open the X posts themselves.

| Rumour | Date | Evidence |
|---|---|---|
| An AI lab broke ECDSA or elliptic-curve signatures (earliest post). | 2026-11-15 | None: no paper, code or signature forgery. One named crypto CTO said he did not believe it (search summary). |
| An AI lab broke RSA-2048 or holds polynomial-time factoring. | 2026-11-24 onward | None public. Aaronson said he heard rumours, then asked not to be cited. A polynomial-time proof would not break RSA without explicit constants and code. |
| Lattice cryptography is threatened (X post). | 2026-11 | Turned out partly true in theory: the Anthropic papers. No practical break. |
| Anthropic and OpenAI hold "bombshells" for cryptanalysis. | 2026-11 week before 11-30 | Aaronson's blog (per MIT Tech Review). It named no result. Aaronson on 2026-11-27 expected a major theoretical result with no imminent danger to deployed systems (per hackernoon). |
| Kobeissi saw an Anthropic result, "very significant", not about RSA. | 2026-11-30 | Matches the lattice papers. |
| Unnamed Google DeepMind researchers found two weaknesses in 1,024-bit RSA systems. | 2026-11 | MIT Technology Review states it. I found no primary source. Not a break of RSA-2048 as used. |
| Google Research posted two AI-written factoring papers. | 2026-11-25 | Public. Aaronson saw nothing of practical relevance. Its bound is slower than the number field sieve (hackernoon). |
| RSA-896 factored (2026-09-19) and RSA-260. | 2026-09 | Engineering effort, no new algorithm (hackernoon). Not a break of RSA-2048. |
| Page "ecdsa.fail" | undated | It is a circuit-cost challenge (qubit-Toffoli benchmark), not a break claim. No curves named. |

I found no primary source for any practical break of RSA, X25519, P-256, ML-KEM or ML-DSA. I found no NIST, ENISA or ANSSI statement. Cloudflare's post mentions a "flurry of rumors" and says nothing points to a practical threat.

Context that is not a rumour: Google's May 2025 estimate puts RSA-2048 at about 1 million noisy qubits for about one week (blog.google, preprint arXiv 2505.15917). The post gives no ECC figure. Current hardware is far below this. This is the standing "harvest now, decrypt later" reason for hybrids.

## 4. Do hybrids still protect recorded traffic if one half is broken?

Yes, for one broken half. Source: IETF `draft-ietf-tls-ecdhe-mlkem`, now a Proposed Standard (datatracker page dated 2026-08-10; it cites RFC 9954 for the analysis).

- The combiner concatenates the two shared secrets and feeds them into the TLS 1.3 key schedule (HKDF). Security holds "as long as at least one of the component algorithms remains secure".
- X25519MLKEM768: ML-KEM secret first, then X25519 (64 bytes). Code point 0x11EC. Recommended "Y".
- SecP256r1MLKEM768 (0x11EB) and SecP384r1MLKEM1024 (0x11ED): recommended "N".
- If ML-KEM falls to a lattice attack: recorded traffic stays safe against classical attackers through X25519, but a quantum attacker with Shor can still break X25519. A recorded session is exposed only if a quantum computer can break X25519 too.
- If X25519 falls to a quantum computer: ML-KEM still protects the session, unless ML-KEM is also broken.
- If both fall, nothing protects the recording. The two halves rest on different problems (elliptic-curve discrete log and Module-LWE), which is what CIRG asks for.
- The analysis depends on the TLS 1.3 transcript. The draft warns against assuming the same safety in other protocols. It also warns about a shared weak RNG across the two halves.
- A pure ML-KEM group would lose this hedge. The draft says the classical half "is not quantum-resistant on its own", so a hybrid is a hedge against lattice failure, not a quantum defence by itself.
- CIRG, IBM and Anthropic all recommend hybrids.

## 5. Does this change the rollout order?

Order: strict HTTPS, stored secrets, private notifications, post-quantum certificate pilot.

No change. Reasons:

- Strict HTTPS defends recorded traffic. That is the harvest-now-decrypt-later case. Cloudflare's own order, encryption first and authentication second, uses the same argument.
- Nothing disclosed weakens X25519MLKEM768 in practice, and the hybrid keeps the classical half as a hedge.
- Nothing disclosed touches symmetric ciphers or hashes, so Argon2id and stored-secret encryption are not newly at risk. This is my inference. No source discusses them.
- The post-quantum certificate pilot should stay last. ML-DSA rests on Module-LWE and Module-SIS (Cloudflare), so the lattice news bears most on it. Signature forgery needs a live attack, not a recording.
- Existing P-256 certificates and the P-256 VAPID key are not newly broken by this news. They stay exposed to a future quantum computer, which was already known.

Inputs to the held questions (the decision itself belongs to tickets 03 and 06):

- Group list: accept hybrid groups only. Do not add a pure ML-KEM group. The Initiative should say so in the Milestone goal.
- Opt-in or default: the disclosures give no reason to make it default sooner. The deciding fact is client compatibility (ticket 03). Cloudflare's 73% figure says many clients already negotiate post-quantum, but it is not data about gx's four target clients.
- Keep the setting built on a list of groups, not one hard-coded group, so that a later change (new group, drop of a group) does not need a redesign. This is the agility CIRG, IBM and NCSC all ask for.

This is a view from reading, not an audit of gx code. I confirmed nothing about Go's group list here (ticket 02 owns that). The map records `server/web/web.go:158` as `MinVersion: tls.VersionTLS12` with no `CurvePreferences`.

## 6. What new evidence would change the plan

- An improved Module-LWE quantum attack with cost near or below 2^128 for ML-KEM-768. Then ML-KEM stops protecting recordings, and hybrids rest on the quantum-breakable X25519 alone. Response: move the Initiative toward a different foundation (for example an unstructured-lattice KEM such as FrodoKEM, if standardized) and prioritize agility.
- A classical attack on Module-LWE or Module-SIS at standard parameters. Response: same, and push the certificate pilot (ML-DSA) off the plan.
- A public break or sub-quadratic-resource quantum factoring/ECDLP estimate (qubit count well under the 2025 Google figure). Response: raise the certificate and VAPID work in the order, since recorded traffic is not affected but signatures would be.
- A reproduced classical break of RSA or ECDSA (paper, code, factors or forged signature). Response: bring forward P-256 certificate and VAPID replacement.
- A flaw in X25519MLKEM768 itself (the combiner, or a library implementation). Response: change the group list.
- NIST or IETF changes: a deprecation of ML-KEM-768, a new recommended group, or a change in code point status.
- The US government naming the algorithms or companies behind "some cryptography currently in use", or a CISA/NSA timeline change.
- Anthropic's own report or the papers being found wrong, or the CIRG statement being revised.

## Gaps and limits

- I could not find Anthropic's primary report (the blog or research post). The cost figure and "confidence" wording come from CIRG, IBM, Cloudflare and press summaries. A follow-up should read the report and papers 1 to 4 (`github.com/anthropics/formal-math/tree/main/lattices/papers`).
- The CIRG fetch rendered the cost figure as "21000". IBM and Cloudflare say 2^1000. I treat 2^1000 as the intended figure.
- I did not replay the Lean proofs, and I did not open the PDFs of the papers.
- I did not fetch the NSA page (Cloudflare links it); the CISA page and the White House PDF carry the same text.
- X posts and the Aaronson blog are known only through MIT Technology Review and the hackernoon timeline.
- The HAWK date (July) is from search summaries, with the primary Anthropic report not found.

## Sources

- Joint industry statement: https://www.anthropic.com/news/joint-statement-post-quantum-cryptography (2026-12-02)
- US statement, PDF: https://www.whitehouse.gov/wp-content/uploads/2026/12/Encryption-Statement.pdf (2026-12-02)
- CISA copy: https://www.cisa.gov/news-events/news/joint-statement-recent-advances-cryptographic-and-cybersecurity-capabilities
- Cloudflare roadmap: https://blog.cloudflare.com/project-quantum-leap/ (2026-12-03)
- Cloudflare: https://blog.cloudflare.com/pq-is-still-safe/
- CIRG: https://cirg.org/statements/1/ (2026-11-30) and https://cirg.org/
- NCSC: https://www.ncsc.gov.uk/news/ncsc-statement-on-recent-post-quantum-cryptography-research (2026-12-01)
- Anthropic papers and Lean repo: https://github.com/anthropics/formal-math/tree/main/lattices
- IBM Research: https://research.ibm.com/blog/anthropic-pqc-security (2026-12-01)
- Hybrid TLS: https://datatracker.ietf.org/doc/draft-ietf-tls-ecdhe-mlkem/
- Google factoring estimate: https://blog.google/security/tracking-cost-of-quantum-factori/ (2025-05-23)
- Rumour coverage (secondary): https://www.technologyreview.com/2026/11/30/1150115/explain-ai-potential-threat-encryption/ and https://hackernoon.com/did-ai-break-rsa-2048-heres-what-the-evidence-actually-says
- ecdsa.fail: https://ecdsa.fail
- HAWK coverage: Leiden University news (August 2026), ePrint 2026/1298 and 2026/1318, via search results only.
