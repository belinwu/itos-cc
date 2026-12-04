Feature: Tests: which tests a project's CI runs, whatever the language
  itos-cc decides which tests CI runs for a change, so no project keeps its
  own planner script. The core is neutral: scenarios are Gherkin .feature
  files and their @ID-... tags, and the smoke file, a commit's trailers and
  an issue's Done when lines all name those IDs. What differs per language
  sits behind one adapter each; the Go adapter reads _test.go files.

  The smoke file, features/smoke.yaml, names the one live scenario of each
  feature file a push's CI runs in place of every one, and the unit tests of
  the language's packages; tests smoke check holds it complete, live and free
  of what no longer exists.

  @ID-TESTS-01 @slice-85
  Scenario: A complete smoke file passes
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: the cart's one central path
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke file complete: 1 feature file, 1 scenario, 0 unit tests"

  @ID-TESTS-02 @slice-85
  Scenario: A feature file with a live scenario and no entry fails
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01
        Scenario: Paying
          When I pay
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: the cart's one central path
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.unlisted", with file "pay.feature"
    And its error output says "pay.feature has live scenarios and no entry in the smoke file"

  @ID-TESTS-03 @slice-85
  Scenario: A feature file with only @wip scenarios needs no entry
    Given "features/later.feature" holds:
      """
      Feature: Later

        @ID-LATER-01 @wip
        Scenario: Not built yet
          When it is built
      """
    And "features/smoke.yaml" holds:
      """
      []
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0

  @ID-TESTS-04 @slice-85
  Scenario: An ID that is no scenario of its file is stale
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-07"
            why: renamed since
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.no-scenario", with file "cart.feature"
    And its error output says "@ID-CART-07 is no scenario of cart.feature"

  @ID-TESTS-05 @slice-85
  Scenario: An ID that is not live is stale
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-02"
            why: it was live once
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.not-live", with file "cart.feature"
    And its error output says "@ID-CART-02 of cart.feature is not live"

  @ID-TESTS-06 @slice-85
  Scenario: An entry whose feature file is gone is stale
    Given "features/smoke.yaml" holds:
      """
      - file: gone.feature
        scenarios:
          - id: "@ID-GONE-01"
            why: the file was deleted
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.no-file", with file "gone.feature"
    And its error output says "gone.feature is no feature file"

  @ID-TESTS-07 @slice-85
  Scenario: An entry listing more than one scenario says why
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: adding
          - id: "@ID-CART-02"
            why: removing
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.more-missing", with file "cart.feature"
    And its error output says "cart.feature lists more than one scenario and says no why in more"

  @ID-TESTS-08 @slice-85
  Scenario: An entry that says why it lists more than one passes
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        more: adding and removing touch different code
        scenarios:
          - id: "@ID-CART-01"
            why: adding
          - id: "@ID-CART-02"
            why: removing
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke file complete: 1 feature file, 2 scenarios, 0 unit tests"

  @ID-TESTS-09 @slice-85
  Scenario: A Go project with no feature file needs every package with a test in the smoke file
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      func TestAdd(t *testing.T) {}

      func helper() {}
      """
    And "pay/pay_test.go" holds:
      """
      package pay

      import "testing"

      func TestPay(t *testing.T) {}
      """
    And "features/smoke.yaml" holds:
      """
      - package: ./cart
        tests:
          - name: TestAdd
            why: the cart adds
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.unlisted", with file "./pay"
    And its error output says "./pay has a Test function and no entry in the smoke file"

  @ID-TESTS-10 @slice-85
  Scenario: A Go package and tests that exist are complete
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      func TestAdd(t *testing.T) {}
      """
    And "features/smoke.yaml" holds:
      """
      - package: ./cart
        tests:
          - name: TestAdd
            why: the cart adds
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke file complete: 0 feature files, 0 scenarios, 1 unit test"

  @ID-TESTS-11 @slice-85
  Scenario: A unit entry whose package or test is gone is stale
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      func TestAdd(t *testing.T) {}
      """
    And "features/smoke.yaml" holds:
      """
      - package: ./cart
        tests:
          - name: TestRemove
            why: removed since
      - package: ./pay
        tests:
          - name: TestPay
            why: the package was deleted
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.no-test", with file "./cart"
    And the problem is "smoke.no-package", with file "./pay"
    And its error output says "TestRemove is no test of ./cart"
    And its error output says "./pay has no Go tests"

  @ID-TESTS-12 @slice-85
  Scenario: With feature files, the Go packages need no entry
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      func TestAdd(t *testing.T) {}
      """
    And "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: the cart's one central path
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0

  @ID-TESTS-13 @slice-85
  Scenario: The feature folder and the smoke file can be named
    Given "specs/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "ci/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: the cart's one central path
      """
    When I run "itos-cc tests smoke check --features specs --smoke ci/smoke.yaml"
    Then it exits with code 0
    And its standard output says "smoke file complete: 1 feature file, 1 scenario, 0 unit tests"

  @ID-TESTS-14 @slice-85
  Scenario: A missing smoke file is an empty one
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.unlisted", with file "cart.feature"

  @ID-TESTS-15 @slice-85
  Scenario: Every problem is reported at once, in the object --json prints
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01
        Scenario: Paying
          When I pay
      """
    And "features/smoke.yaml" holds:
      """
      - file: gone.feature
        scenarios:
          - id: "@ID-GONE-01"
            why: the file was deleted
      """
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And its problems in --json are:
      | rule           | exit |
      | smoke.unlisted | 1    |
      | smoke.unlisted | 1    |
      | smoke.no-file  | 1    |

  @ID-TESTS-16 @slice-85
  Scenario: The help of tests smoke check is its own, however it is asked for
    When I run "itos-cc help tests smoke check"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests smoke check [options]"
    And its standard output says "--features DIR"
    And its standard output says "--smoke FILE"
    And its standard output says "smoke.more-missing"
    When I run "itos-cc tests smoke check --help"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests smoke check [options]"

  @ID-TESTS-17 @slice-85
  Scenario: The tests group and its smoke group name their subcommands
    When I run "itos-cc tests smoke --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule            | exit |
      | command.missing | 80   |
    When I run "itos-cc tests smoke nope"
    Then it exits with code 81
    And its error output says "there is no command"
    And its error output says "The subcommands of tests smoke are check"
    When I run "itos-cc help tests smoke"
    Then it exits with code 0
    And its standard output says "check  hold the smoke file"

  @ID-TESTS-100 @slice-86
  Scenario: plan --full plans every live scenario and every package
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan --full --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons" equal to []
    And its JSON output has "jobs.0.name" equal to "go-scenarios-1"
    And its JSON output has "jobs.0.kind" equal to "scenarios"
    And its JSON output has "jobs.0.shard.of" equal to 1
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.3" equal to null
    And its JSON output has "jobs.0.report" equal to "go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@ID-CART-01,@ID-CART-02,@ID-CART-03' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.name" equal to "go-unit-1"
    And its JSON output has "jobs.1.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.1.tests.0.name" equal to ""
    And its JSON output has "jobs.1.command" equal to "go test ./billing && go test ./tax"
    When I run "itos-cc tests plan --full"
    Then it exits with code 0
    And its standard output says "go-scenarios-1: go test ./features -godog.tags='@ID-CART-01,@ID-CART-02,@ID-CART-03'"
    And its standard output says "go-unit-1: go test ./billing && go test ./tax"

  @ID-TESTS-101 @slice-86
  Scenario: Without a trailer or an issue the plan is the smoke set
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      docs: say hello
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.0.scenarios.0.file" equal to "cart.feature"
    And its JSON output has "jobs.0.scenarios.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.tests.0.name" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-102 @slice-86
  Scenario: Scenarios and Test trailers name tests, their commit as the source
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      feat: empty the cart

      Scenarios: ID-CART-03, @ID-CART-02
      Test: ./tax TestRate
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" matching "^trailer [0-9a-f]{8}$"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke,@ID-CART-02,@ID-CART-03' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$' && go test ./tax -run '^(TestRate)$'"
    And its JSON output has "jobs.1.tests.1.sources.0" matching "^trailer [0-9a-f]{8}$"

  @ID-TESTS-103 @slice-86
  Scenario: A Done when line is read as a shell reads it
    Given a Go project of a cart feature and two packages
    And "issue-12.md" holds:
      """
      ## Done when

      - `env CGO_ENABLED=0 go test ./billing -run '^TestRefund$' > out.txt 2>&1`
      - `sh -c 'go test ./tax -run TestRate && go test ./cart'`
      - `go test ./features -godog.tags=@ID-CART-02`
      - Scenarios @ID-CART-03

      ## Notes

      go test ./ignored
      """
    And everything is committed with the message:
      """
      docs: nothing to run
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --issue issue-12.md --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" equal to "issue issue-12.md"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal|TestRefund)$' && go test ./cart && go test ./tax -run '^(TestRate)$'"
    And its JSON output has "jobs.1.tests.2.package" equal to "./cart"
    And its JSON output has "jobs.1.tests.2.name" equal to ""

  @ID-TESTS-104 @slice-86
  Scenario: A Done when line is read inside $(...) and after commas
    Given a Go project of a cart feature and two packages
    And "issue-13.md" holds:
      """
      Done when: `go test ./tax -run TestRate`, `out=$(go test ./billing -run TestRefund)`, go test ./cart -run TestAdd, go test ./pay
      """
    And everything is committed with the message:
      """
      docs: nothing to run
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --issue issue-13.md --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal|TestRefund)$' && go test ./cart -run '^(TestAdd)$' && go test ./pay && go test ./tax -run '^(TestRate)$'"

  @ID-TESTS-105 @slice-86
  Scenario: A Done when line the plan cannot read plans the full suite
    Given a Go project of a cart feature and two packages
    And "issue-14.md" holds:
      """
      ## Done when

      - go test ./billing -run 'TestRefund
      """
    And everything is committed with the message:
      """
      docs: nothing to run
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --issue issue-14.md --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "issue-14.md.*go test"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.1.command" equal to "go test ./billing && go test ./tax"

  @ID-TESTS-106 @slice-86
  Scenario: An ID that is no live scenario plans the full suite
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      feat: save the cart

      Scenarios: ID-CART-04, ID-CART-99
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "@ID-CART-04 is no live scenario"
    And its JSON output has "reasons.1" matching "@ID-CART-99 is no live scenario"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"

  @ID-TESTS-107 @slice-86
  Scenario: An unreadable FROM plans the full suite, an unreadable TO fails
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan 0000000000000000000000000000000000000000 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "0000000000000000000000000000000000000000 is no commit"
    And its JSON output has "jobs.0.name" equal to "go-scenarios-1"
    When I run "itos-cc tests plan HEAD nope --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule          | exit |
      | plan.bad-rev  | 80   |

  @ID-TESTS-108 @slice-86
  Scenario: --full with --shards 2 balances the jobs by a timings file
    Given a Go project of a cart feature and two packages
    And "times.json" holds:
      """
      {"schema": 1, "go": {"scenarios": {"@ID-CART-01": 4, "@ID-CART-02": 6}, "packages": {"./billing": 3, "./tax": 1}}}
      """
    When I run "itos-cc tests plan --full --shards 2 --timings times.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.name" equal to "go-scenarios-1"
    And its JSON output has "jobs.0.shard.index" equal to 1
    And its JSON output has "jobs.0.shard.of" equal to 2
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.1.name" equal to "go-scenarios-2"
    And its JSON output has "jobs.1.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.1.scenarios.1.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.2.name" equal to "go-unit-1"
    And its JSON output has "jobs.2.command" equal to "go test ./billing"
    And its JSON output has "jobs.3.name" equal to "go-unit-2"
    And its JSON output has "jobs.3.command" equal to "go test ./tax"

  @ID-TESTS-109 @slice-86
  Scenario: A timings file that is not there balances the shards by count
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan --full --shards 2 --timings gone.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.1.scenarios.0.id" equal to "@ID-CART-02"
    And "bad.json" holds:
      """
      not timings
      """
    When I run "itos-cc tests plan --full --timings bad.json --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule             | exit |
      | timings.invalid  | 80   |

  @ID-TESTS-110 @slice-86
  Scenario: itos-cc.yaml can override the scenario command template
    Given a Go project of a cart feature and two packages
    And "itos-cc.yaml" holds:
      """
      tests:
        go:
          scenarios: make scenarios IDS="{ids}" TAGS={tags} OUT={report}
      """
    When I run "itos-cc tests plan --full --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.command" equal to "make scenarios IDS=\"ID-CART-01 ID-CART-02 ID-CART-03\" TAGS='@ID-CART-01,@ID-CART-02,@ID-CART-03' OUT=go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.0.report" equal to "go-scenarios-1.cucumber.json"

  @ID-TESTS-111 @slice-86
  Scenario: tests plan needs a range or --full, and its help is its own
    When I run "itos-cc tests plan --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule       | exit |
      | plan.args  | 80   |
    When I run "itos-cc help tests plan"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests plan [options]"
    And its standard output says "--shards N"
    And its standard output says "--timings FILE"
    And its standard output says "--smoke-tag TAG"
    And its standard output does not say "--smoke FILE"
    And its standard output says "plan.bad-rev"

  @ID-TESTS-112 @slice-86
  Scenario: --smoke-tag picks the smoke scenarios by another tag
    Given a Go project of a cart feature and two packages
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01 @fast
        Scenario: Paying
          When I pay

        @ID-PAY-02 @fast @wip
        Scenario: Paying later
          When I pay later
      """
    And everything is committed with the message:
      """
      docs: nothing to run
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --smoke-tag @fast --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-PAY-01"
    And its JSON output has "jobs.0.scenarios.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@fast' -godog.format=cucumber:go-scenarios-1.cucumber.json"

  @slice-88 @wip
  Scenario: A feature file with a live @smoke scenario is complete
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        # the cart's central path
        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @slice-88 @wip
  Scenario: A feature file with a live scenario and no @smoke scenario fails
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01
        Scenario: Paying
          When I pay
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "pay.feature"
    And its error output says "pay.feature has live scenarios and no live @smoke scenario"

  @slice-88 @wip
  Scenario: A feature file with only @wip scenarios needs no @smoke scenario
    Given "features/later.feature" holds:
      """
      Feature: Later

        @ID-LATER-01 @wip
        Scenario: Not built yet
          When it is built
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0

  @slice-88 @wip
  Scenario: A @smoke tag on a @wip scenario fails, and the only @smoke scenario must be live
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @smoke @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And its problems in --json are:
      | rule          | exit |
      | smoke.missing | 1    |
      | smoke.wip     | 1    |
    And the problem is "smoke.wip", with file and id

  @slice-88 @wip
  Scenario: A @smoke scenario with no ID that is @wip is named by its line
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @smoke @wip
        Scenario: Removing an item later
          When I remove an item
      """
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And the problem is "smoke.wip", with file and line
    And its error output says "line 7 of cart.feature is tagged @smoke and @wip"

  @slice-88 @wip
  Scenario: A @smoke tag on a feature or a rule marks its scenarios
    Given "features/cart.feature" holds:
      """
      @smoke
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @slice-88 @wip
  Scenario: A Go project with no feature file needs a //itos-cc:smoke test in every package with tests
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      // TestAdd checks the cart adds.
      //itos-cc:smoke
      func TestAdd(t *testing.T) {}

      func helper() {}
      """
    And "pay/pay_test.go" holds:
      """
      package pay

      import "testing"

      func TestPay(t *testing.T) {}
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "./pay"
    And its error output says "./pay has a Test function and no //itos-cc:smoke test"

  @slice-88 @wip
  Scenario: A Go project whose packages each have a directive test is complete
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      //itos-cc:smoke
      func TestAdd(t *testing.T) {}
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 0 feature files, 0 scenarios, 1 unit test"

  @slice-88 @wip
  Scenario: With feature files, the Go packages need no directive test
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      func TestAdd(t *testing.T) {}
      """
    And "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0

  @slice-88 @wip
  Scenario: The smoke tag and the feature folder can be named
    Given "specs/cart.feature" holds:
      """
      Feature: Cart

        @core @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    When I run "itos-cc tests smoke check --features specs"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "cart.feature"
    When I run "itos-cc tests smoke check --features specs --smoke-tag @core"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @slice-88 @wip
  Scenario: A smoke file is no longer read
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: the cart's one central path
      """
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "cart.feature"
    When I run "itos-cc tests smoke check --smoke features/smoke.yaml"
    Then it exits with code 80

  @slice-88 @wip
  Scenario: Every problem is reported at once, with the counts in --json
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01
        Scenario: Paying
          When I pay
      """
    And "features/later.feature" holds:
      """
      Feature: Later

        @smoke @ID-LATER-01 @wip
        Scenario: Not built yet
          When it is built
      """
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And its problems in --json are:
      | rule          | exit |
      | smoke.missing | 1    |
      | smoke.wip     | 1    |

  @slice-88 @wip
  Scenario: The help of tests smoke check names the tag and its rules
    When I run "itos-cc help tests smoke check"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests smoke check [options]"
    And its standard output says "--features DIR"
    And its standard output says "--smoke-tag TAG"
    And its standard output says "smoke.missing"
    And its standard output says "smoke.wip"
    And its standard output says "//itos-cc:smoke"
    When I run "itos-cc tests smoke check --help"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests smoke check [options]"
