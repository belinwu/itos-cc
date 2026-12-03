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
